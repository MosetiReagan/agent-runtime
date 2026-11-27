export type Resources = {cpu:number; memory_mb:number; disk_gb:number};
export type MachineRecord = {id:string; state:string; resources:Resources; [key:string]:unknown};
export type Execution = {id:string; state:string; stdout:string; stderr:string; exit_code:number; truncated:boolean; error?:string};
export class RuntimeAPIError extends Error {constructor(public status:number,public body:string){super(`Runtime HTTP ${status}: ${body}`)}}
export class Client {
 readonly baseURL:string;
 constructor(readonly apiKey:string,baseURL="http://127.0.0.1:8080") {const url=new URL(baseURL);if(url.protocol!=="https:"&&!(url.protocol==="http:"&&["127.0.0.1","localhost","[::1]"].includes(url.hostname)))throw new Error("Remote API requires HTTPS");if(apiKey.length<32)throw new Error("API key too short");this.baseURL=baseURL.replace(/\/$/,"")}
 async request<T>(method:string,path:string,body?:unknown,idempotencyKey?:string):Promise<T>{const response=await this.response(method,path,body,idempotencyKey);return await response.json() as T}
 async response(method:string,path:string,body?:unknown,idempotencyKey?:string):Promise<Response>{const headers:Record<string,string>={Authorization:`Bearer ${this.apiKey}`,"Content-Type":"application/json"};if(idempotencyKey)headers["Idempotency-Key"]=idempotencyKey;const response=await fetch(this.baseURL+"/v1"+path,{method,headers,body:body===undefined?undefined:JSON.stringify(body),signal:AbortSignal.timeout(310000),redirect:"error"});if(!response.ok)throw new RuntimeAPIError(response.status,(await response.text()).slice(0,65536));return response}
 async create(template:string,resources:Resources,persistence=true,idempotencyKey=crypto.randomUUID()):Promise<Machine>{return new Machine(this,await this.request<MachineRecord>("POST","/machines",{template,resources,persistence},idempotencyKey))}
 async list():Promise<Machine[]>{const value=await this.request<{machines:MachineRecord[]}>("GET","/machines");return value.machines.map(record=>new Machine(this,record))}
 async get(id:string):Promise<Machine>{return new Machine(this,await this.request<MachineRecord>("GET","/machines/"+encodeURIComponent(id)))}
}
export class Machine {
 constructor(readonly client:Client,public record:MachineRecord){}
 get id(){return this.record.id} get path(){return "/machines/"+encodeURIComponent(this.id)}
 async start(){return this.client.request("POST",this.path+"/start")}
 async stop(){return this.client.request("POST",this.path+"/stop")}
 async restart(){return this.client.request("POST",this.path+"/restart")}
 async destroy(){return this.client.request("DELETE",this.path)}
 async exec(command:string,timeoutSeconds=60):Promise<Execution>{let result=await this.client.request<Execution>("POST",this.path+"/exec",{command,timeout_seconds:timeoutSeconds});const deadline=Date.now()+(timeoutSeconds+10)*1000;while(result.state==="RUNNING"){if(Date.now()>deadline)throw new Error("Execution polling deadline");await new Promise(resolve=>setTimeout(resolve,100));result=await this.execution(result.id)}return result}
 async execution(id:string){return this.client.request<Execution>("GET",this.path+"/executions/"+encodeURIComponent(id))}
 async cancel(id:string){return this.client.request("POST",this.path+"/executions/"+encodeURIComponent(id)+"/cancel")}
 async *stream(id:string):AsyncGenerator<unknown>{const response=await this.client.response("GET",this.path+"/executions/"+encodeURIComponent(id)+"/stream");if(!response.body)throw new Error("Missing stream");const reader=response.body.getReader();const decoder=new TextDecoder();let buffer="";try{while(true){const chunk=await reader.read();if(chunk.done)break;buffer+=decoder.decode(chunk.value,{stream:true});if(buffer.length>4*1024*1024)throw new Error("Oversized stream frame");let end:number;while((end=buffer.indexOf("\n"))>=0){const line=buffer.slice(0,end);buffer=buffer.slice(end+1);if(line)yield JSON.parse(line)}}if(buffer.trim())throw new Error("Incomplete stream frame")}finally{reader.releaseLock()}}
 async upload(path:string,data:Uint8Array){if(data.length>8*1024*1024)throw new Error("Upload exceeds 8 MiB");let text="";for(let offset=0;offset<data.length;offset+=8192)text+=String.fromCharCode(...data.subarray(offset,offset+8192));return this.client.request("POST",this.path+"/files?path="+encodeURIComponent(path),{content_base64:btoa(text)})}
 async download(path:string){const response=await this.client.response("GET",this.path+"/files?path="+encodeURIComponent(path));return new Uint8Array(await response.arrayBuffer())}
 async checkpoint(){return this.client.request("POST",this.path+"/checkpoints")}
 async checkpoints(){return this.client.request("GET",this.path+"/checkpoints")}
 async restore(id:string){return this.client.request("POST",this.path+"/checkpoints/"+encodeURIComponent(id)+"/restore")}
}
