import assert from "node:assert/strict";
import {webcrypto} from "node:crypto";
import {pathToFileURL} from "node:url";
globalThis.crypto ??= webcrypto;
const {Client} = await import(pathToFileURL(process.env.RUNSTEAD_TS_MODULE));
const client = new Client(process.env.RUNSTEAD_API_KEY, process.env.RUNSTEAD_URL);
const foreign = new Client(process.env.RUNSTEAD_TEST_OTHER_KEY, process.env.RUNSTEAD_URL);
let machine;
try {
  machine = await client.create("default",{cpu:1,memory_mb:256,disk_gb:1},true,"typescript-workflow");
  assert.equal((await client.create("default",{cpu:1,memory_mb:256,disk_gb:1},true,"typescript-workflow")).id,machine.id);
  await assert.rejects(foreign.get(machine.id),e => e.status===404);
  assert.equal((await machine.exec("printf verified")).stdout,"verified");
  let text = "";
  for await (const event of machine.execStream("printf first; sleep 0.15; printf second")) if (event.type==="output") text += event.stdout;
  assert.equal(text,"firstsecond");
  const data = new Uint8Array([0,255,128,10,65]);
  await machine.upload("disk.bin",data);
  assert.deepEqual(await machine.download("disk.bin"),data);
  const execution = await machine.startExecution("sleep 30");
  await machine.cancel(execution.id);
  await machine.stop();
  const checkpoint = await machine.checkpoint();
  await machine.start();
  await machine.upload("disk.bin",new Uint8Array([1,2,3]));
  await machine.stop();
  await machine.restore(checkpoint.id);
  await machine.start();
  assert.deepEqual(await machine.download("disk.bin"),data);
  assert.ok((await client.list()).some(item => item.id===machine.id));
  console.log("TypeScript SDK fixture: tenant isolation, replay, streaming, cancellation, binary transfer and checkpoint restore passed; simulated software scope.");
} finally {
  if (machine) { await machine.destroy(); await machine.waitForState("DESTROYED"); }
}
