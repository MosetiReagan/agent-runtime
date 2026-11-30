export type Resources = {cpu: number; memory_mb: number; disk_gb: number};
export type PublishedPort = {protocol: "tcp" | "udp"; host_port: number; guest_port: number};
export type MachineRecord = {id: string; state: string; resources: Resources; [key: string]: unknown};
export type Execution = {id: string; state: string; stdout: string; stderr: string; exit_code: number; truncated: boolean; error?: string};
export type ExecutionEvent =
  | {type: "output"; stdout: string; stderr: string}
  | {type: "exit"; state: string; exit_code: number; truncated: boolean; error?: string};
export type Operation = {id: string; action: string; status: string; phase?: string; created_at: string; updated_at: string};
export type Backup = {id: string; machine_id: string; size_bytes: number; created_at: string; expires_at: string};
export type Image = {id: string; version: string; architecture: string; sha256: string; size_bytes: number; signature: string};

export class RuntimeAPIError extends Error {
  readonly code?: string;
  readonly requestID?: string;
  readonly machineID?: string;
  constructor(public status: number, public body: string) {
    super("Runtime HTTP " + status + ": " + body);
    try {
      const error = JSON.parse(body);
      if (typeof error?.code === "string") this.code = error.code;
      if (typeof error?.request_id === "string") this.requestID = error.request_id;
      if (typeof error?.machine_id === "string") this.machineID = error.machine_id;
    } catch { /* Non-JSON upstream errors still carry status and bounded body. */ }
  }
}

export type ClientOptions = {timeoutMS?: number; readRetries?: number; signal?: AbortSignal};
const MAX_RESPONSE = 12 * 1024 * 1024;

async function readBytes(response: Response, limit: number, truncate = false): Promise<Uint8Array> {
  const declared = Number(response.headers.get("Content-Length"));
  if (!truncate && Number.isFinite(declared) && declared > limit) {
    await response.body?.cancel().catch(() => undefined);
    throw new Error("Response exceeds SDK limit");
  }
  const reader = response.body?.getReader();
  if (!reader) return new Uint8Array();
  const chunks: Uint8Array[] = [];
  let size = 0;
  try {
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      const left = limit - size;
      if (chunk.value.length > left && !truncate) throw new Error("Response exceeds SDK limit");
      const accepted = chunk.value.subarray(0, left);
      chunks.push(accepted);
      size += accepted.length;
      if (truncate && size === limit) break;
    }
  } finally {
    await reader.cancel().catch(() => undefined);
    reader.releaseLock();
  }
  const result = new Uint8Array(size);
  let offset = 0;
  for (const chunk of chunks) { result.set(chunk, offset); offset += chunk.length; }
  return result;
}

function executionEvent(value: unknown): ExecutionEvent {
  if (!value || typeof value !== "object") throw new Error("Invalid execution stream event");
  const event = value as Record<string, unknown>;
  if (event.type === "output" && (typeof event.stdout === "string" || typeof event.stderr === "string") &&
      (event.stdout === undefined || typeof event.stdout === "string") &&
      (event.stderr === undefined || typeof event.stderr === "string")) {
    return {type: "output", stdout: (event.stdout ?? "") as string, stderr: (event.stderr ?? "") as string};
  }
  if (event.type === "exit" && ["COMPLETED", "CANCELLED"].includes(event.state as string) &&
      Number.isInteger(event.exit_code) && typeof event.truncated === "boolean" &&
      (event.error === undefined || typeof event.error === "string")) return event as ExecutionEvent;
  throw new Error("Invalid execution stream event");
}

export class Client {
  readonly baseURL: string;
  readonly timeoutMS: number;
  readonly readRetries: number;

  constructor(readonly apiKey: string, baseURL = "http://127.0.0.1:8080", readonly options: ClientOptions = {}) {
    const url = new URL(baseURL);
    const loopback = ["127.0.0.1", "localhost", "[::1]"].includes(url.hostname);
    if (url.username || url.password || url.search || url.hash) throw new Error("Invalid runtime endpoint");
    if (url.protocol !== "https:" && !(url.protocol === "http:" && loopback)) throw new Error("Remote API requires HTTPS");
    if (!apiKey || apiKey.length > 256 || /[\r\n]/.test(apiKey)) throw new Error("Invalid API key");
    this.baseURL = baseURL.replace(/\/+$/, "");
    this.timeoutMS = options.timeoutMS ?? 310000;
    this.readRetries = options.readRetries ?? 1;
    if (!(this.timeoutMS > 0) || !Number.isFinite(this.timeoutMS) || !Number.isInteger(this.readRetries) || this.readRetries < 0 || this.readRetries > 3) {
      throw new Error("Expected positive timeout and 0-3 read retries");
    }
  }

  async request<T>(method: string, path: string, body?: unknown, idempotencyKey?: string): Promise<T> {
    const response = await this.response(method, path, body, idempotencyKey);
    const data = await readBytes(response, MAX_RESPONSE);
    return (data.length ? JSON.parse(new TextDecoder("utf-8", {fatal: true}).decode(data)) : undefined) as T;
  }

  async response(method: string, path: string, body?: unknown, idempotencyKey?: string): Promise<Response> {
    const headers: Record<string, string> = {Authorization: "Bearer " + this.apiKey, "Content-Type": "application/json"};
    if (idempotencyKey) headers["Idempotency-Key"] = idempotencyKey;
    const retries = method.toUpperCase() === "GET" ? this.readRetries : 0;
    for (let attempt = 0; ; attempt++) {
      try {
        const deadline = AbortSignal.timeout(this.timeoutMS);
        const signal = this.options.signal ? AbortSignal.any([deadline, this.options.signal]) : deadline;
        const response = await fetch(this.baseURL + "/v1" + path, {
          method, headers, body: body === undefined ? undefined : JSON.stringify(body), signal, redirect: "error",
        });
        if (!response.ok) {
          const data = await readBytes(response, 65536, true);
          throw new RuntimeAPIError(response.status, new TextDecoder().decode(data));
        }
        return response;
      } catch (error) {
        const retryable = error instanceof TypeError || (error instanceof RuntimeAPIError && [502, 503, 504].includes(error.status));
        if (attempt >= retries || !retryable || this.options.signal?.aborted) throw error;
        await new Promise(resolve => setTimeout(resolve, 100 * 2 ** attempt));
      }
    }
  }

  async create(template: string, resources: Resources, persistence = true,
               idempotencyKey = crypto.randomUUID(), ports: PublishedPort[] = [], discardDiskOnStop = false): Promise<Machine> {
    const record = await this.request<MachineRecord>("POST", "/machines", {
      template, resources, persistence: persistence && !discardDiskOnStop, ports,
      discard_disk_on_stop: discardDiskOnStop || undefined,
    }, idempotencyKey);
    return new Machine(this, record);
  }

  async list(): Promise<Machine[]> {
    const machines: Machine[] = [];
    let cursor = "";
    while (true) {
      const path = cursor ? "/machines?after=" + encodeURIComponent(cursor) : "/machines";
      const page = await this.request<{machines: MachineRecord[]; next_cursor?: string}>("GET", path);
      machines.push(...page.machines.map(record => new Machine(this, record)));
      if (!page.next_cursor) return machines;
      if (!page.machines.length || page.next_cursor <= cursor) throw new Error("Invalid machine list cursor");
      cursor = page.next_cursor;
    }
  }

  async get(id: string): Promise<Machine> {
    return new Machine(this, await this.request<MachineRecord>("GET", "/machines/" + encodeURIComponent(id)));
  }

  async images(): Promise<Image[]> { return this.request("GET", "/images"); }
  async usage(): Promise<unknown> { return this.request("GET", "/usage"); }
}

export class Machine {
  constructor(readonly client: Client, public record: MachineRecord) {}

  get id() { return this.record.id; }
  get path() { return "/machines/" + encodeURIComponent(this.id); }

  start(key?: string) { return this.client.request("POST", this.path + "/start", undefined, key); }
  stop(key?: string) { return this.client.request("POST", this.path + "/stop", undefined, key); }
  restart(key?: string) { return this.client.request("POST", this.path + "/restart", undefined, key); }
  destroy(key?: string) { return this.client.request("DELETE", this.path, undefined, key); }
  resizeDisk(diskGB: number, key?: string) { return this.client.request<MachineRecord>("PATCH", this.path + "/disk", {disk_gb: diskGB}, key); }

  async operations(): Promise<Operation[]> {
    return (await this.client.request<{operations: Operation[]}>("GET", this.path + "/operations")).operations;
  }

  async waitForState(state: string, timeoutMS = 115000): Promise<Machine> {
    const end = Date.now() + timeoutMS;
    for (;;) {
      this.record = (await this.client.get(this.id)).record;
      if (this.record.state === state) return this;
      if (this.record.state === "FAILED") throw new Error("Machine entered FAILED state");
      if (Date.now() >= end) throw new Error("Machine did not reach " + state);
      await new Promise(resolve => setTimeout(resolve, 500));
    }
  }

  startExecution(command: string, timeoutSeconds = 60, env?: Record<string, string>, workingDirectory?: string) {
    return this.client.request<Execution>("POST", this.path + "/exec", {
      command, timeout_seconds: timeoutSeconds, env, working_directory: workingDirectory,
    });
  }

  async exec(command: string, timeoutSeconds = 60): Promise<Execution> {
    let result = await this.startExecution(command, timeoutSeconds);
    const deadline = Date.now() + (timeoutSeconds + 10)*1000;
    while (result.state === "RUNNING") {
      if (Date.now() > deadline) throw new Error("Execution polling deadline");
      await new Promise(resolve => setTimeout(resolve, 100));
      result = await this.execution(result.id);
    }
    return result;
  }

  private executionPath(id: string) { return this.path + "/executions/" + encodeURIComponent(id); }
  execution(id: string) { return this.client.request<Execution>("GET", this.executionPath(id)); }
  cancel(id: string) { return this.client.request("POST", this.executionPath(id) + "/cancel"); }

  async *execStream(command: string, timeoutSeconds = 60): AsyncGenerator<ExecutionEvent> {
    const execution = await this.startExecution(command, timeoutSeconds);
    yield* this.stream(execution.id);
  }

  async *stream(id: string): AsyncGenerator<ExecutionEvent> {
    const response = await this.client.response("GET", this.executionPath(id) + "/stream");
    if (!response.body) throw new Error("Missing execution stream");
    const reader = response.body.getReader();
    const decoder = new TextDecoder("utf-8", {fatal: true});
    const limit = 12*1024*1024;
    let buffer = "";
    try {
      for (;;) {
        const chunk = await reader.read();
        if (chunk.done) break;
        buffer += decoder.decode(chunk.value, {stream: true});
        let end: number;
        while ((end = buffer.indexOf("\n")) >= 0) {
          if (new TextEncoder().encode(buffer.slice(0, end)).length > limit) throw new Error("Execution stream frame exceeds limit");
          const event = executionEvent(JSON.parse(buffer.slice(0, end)));
          buffer = buffer.slice(end + 1);
          yield event;
          if (event.type === "exit") return;
        }
        if (new TextEncoder().encode(buffer).length > limit) throw new Error("Execution stream frame exceeds limit");
      }
      decoder.decode();
      throw new Error("Execution stream ended before an exit result");
    } finally {
      await reader.cancel().catch(() => undefined);
      reader.releaseLock();
    }
  }

  private filePath(path: string) { return this.path + "/files?path=" + encodeURIComponent(path); }

  async upload(path: string, data: Uint8Array) {
    if (data.length > 8*1024*1024) throw new Error("Upload exceeds 8 MiB");
    let text = "";
    for (let offset = 0; offset < data.length; offset += 8192) text += String.fromCharCode(...data.subarray(offset, offset + 8192));
    return this.client.request("POST", this.filePath(path), {content_base64: btoa(text)});
  }

  async download(path: string) {
    const response = await this.client.response("GET", this.filePath(path));
    return readBytes(response, 8 * 1024 * 1024);
  }

  listFiles(path = "/") { return this.client.request("GET", this.filePath(path)); }
  deleteFile(path: string) { return this.client.request("DELETE", this.filePath(path)); }
  checkpoint() { return this.client.request("POST", this.path + "/checkpoints"); }
  checkpoints() { return this.client.request("GET", this.path + "/checkpoints"); }
  restore(id: string) { return this.client.request("POST", this.path + "/checkpoints/" + encodeURIComponent(id) + "/restore"); }
  deleteCheckpoint(id: string) { return this.client.request("DELETE", this.path + "/checkpoints/" + encodeURIComponent(id)); }
  backup() { return this.client.request<Backup>("POST", this.path + "/backups"); }
  backups() { return this.client.request<{backups: Backup[]}>("GET", this.path + "/backups"); }
  restoreBackup(id: string, source?: string) {
    const query = source ? "?source_machine=" + encodeURIComponent(source) : "";
    return this.client.request("POST", this.path + "/backups/" + encodeURIComponent(id) + "/restore" + query);
  }
}
