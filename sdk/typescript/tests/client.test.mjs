import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {afterEach, test} from "node:test";
import {Client, Machine, RuntimeAPIError} from "../dist/index.js";

const fixture = JSON.parse(readFileSync(process.env.RUNSTEAD_CONTRACT_FIXTURES ?? new URL("../../contracts/behavior.json", import.meta.url)));
const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });
const client = options => new Client("fixture-key", "http://127.0.0.1:8080", options);
const machine = c => new Machine(c, {id:"workspace", state:"RUNNING", resources:{cpu:1,memory_mb:256,disk_gb:1}});

for (const scenario of fixture.streams) {
  test("shared stream contract: " + scenario.name, async () => {
    const bytes = new TextEncoder().encode(scenario.data);
    let cancelled = false;
    globalThis.fetch = async () => new Response(new ReadableStream({
      start(controller) { for (const byte of bytes) controller.enqueue(new Uint8Array([byte])); },
      pull(controller) { if (!scenario.valid) controller.close(); },
      cancel() { cancelled = true; },
    }));
    const collect = async () => { const events = []; for await (const event of machine(client()).stream("job")) events.push(event); return events; };
    if (scenario.valid) {
      const events = await collect();
      assert.equal(events.filter(e => e.type === "output").map(e => e.stdout).join(""), scenario.stdout);
      assert.equal(events.at(-1).type, "exit");
      assert.ok(cancelled);
    } else await assert.rejects(collect);
  });
}

test("only transient reads retry; mutations are attempted once", async () => {
  let calls = [];
  globalThis.fetch = async (_url, init) => {
    calls.push(init.method);
    return calls.length === 1 || init.method === "POST" ? new Response(JSON.stringify(fixture.error),{status:503}) : Response.json({machines:[]});
  };
  assert.deepEqual(await client().request("GET","/machines"),{machines:[]});
  await assert.rejects(client().request("POST","/machines",{},"fixed-key"),RuntimeAPIError);
  assert.deepEqual(calls,["GET","GET","POST"]);
});

test("structured error and bounded upstream body", async () => {
  globalThis.fetch = async () => new Response(JSON.stringify(fixture.error),{status:409});
  await assert.rejects(client().request("GET","/machines"), e => e.code === fixture.error.code && e.requestID === fixture.error.request_id && e.machineID === fixture.error.machine_id);
  globalThis.fetch = async () => new Response("x".repeat(100000),{status:400});
  await assert.rejects(client().request("GET","/machines"), e => e.body.length === 65536);
});

test("pagination follows cursors and rejects repeated or empty pages", async () => {
  let urls = [];
  globalThis.fetch = async url => { urls.push(url); return Response.json(urls.length === 1 ? {machines:[{id:"a"}],next_cursor:"a"} : {machines:[{id:"b"}],next_cursor:""}); };
  assert.deepEqual((await client().list()).map(m => m.id),["a","b"]);
  assert.ok(urls[1].endsWith("after=a"));
  globalThis.fetch = async () => Response.json({machines:[],next_cursor:"a"});
  await assert.rejects(client().list(),/cursor/);
});

test("uploads and chunked downloads enforce 8 MiB", async () => {
  globalThis.fetch = async () => { throw new Error("oversized upload reached network"); };
  await assert.rejects(machine(client()).upload("file",new Uint8Array(8*1024*1024+1)),/Upload/);
  globalThis.fetch = async () => new Response(new Uint8Array(8*1024*1024+1));
  await assert.rejects(machine(client()).download("file"),/limit/);
  globalThis.fetch = async () => new Response(new Uint8Array([0,255,128]));
  assert.deepEqual(await machine(client()).download("file"),new Uint8Array([0,255,128]));
});

test("JSON responses are bounded and aborted requests do not retry", async () => {
  globalThis.fetch = async () => new Response("x".repeat(12*1024*1024+1));
  await assert.rejects(client().request("GET","/machines"),/limit/);
  const controller = new AbortController(); controller.abort();
  let count = 0;
  globalThis.fetch = async (_url, init) => { count++; init.signal.throwIfAborted(); };
  await assert.rejects(client({signal:controller.signal}).request("GET","/machines"));
  assert.equal(count,1);
});

test("credentials never follow redirects", async () => {
  globalThis.fetch = async (_url, init) => { assert.equal(init.redirect,"error"); return Response.json({}); };
  await client().request("GET","/version");
});
