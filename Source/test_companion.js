// Run with test_companion.py. Exercise the shipped worker against a real
// Go listener with a simulated browser API and no real browsing history.
const {readFileSync}=require('node:fs')
const vm=require('node:vm')
const assert=require('node:assert/strict')
const {createHash}=require('node:crypto')
const manifest=require('../Companion/manifest.json')
const hash=createHash('sha256').update(Buffer.from(manifest.key,'base64')).digest('hex')
const origin='chrome-extension://'+hash.slice(0,32).replace(/./g,c=>'abcdefghijklmnop'[parseInt(c,16)])
const wait=async()=>new Promise(resolve=>setTimeout(resolve,180))
function event(){return {addListener(fn){this.run=fn}}}
let tabs=[],status='',session={}
const chrome={
    runtime:{onInstalled:event(),onStartup:event()},
    action:{onClicked:event(),setTitle:async({title})=>{status=title}},
    alarms:{onAlarm:event(),create:async(name,details)=>{assert.equal(name,'presence');assert.equal(details.periodInMinutes,0.5)}},
    storage:{session:{get:async()=>session,set:async data=>session=data}},
    tabs:{onUpdated:event(),onRemoved:event(),query:async({url})=>{
        assert.equal(url,'https://*.dataannotation.tech/*')
        return tabs.filter(t=>/^https:\/\/([a-z0-9-]+\.)*dataannotation\.tech\//.test(t.url))
    }}
}
const context=vm.createContext({chrome,crypto:globalThis.crypto,AbortSignal,
    fetch:async(url,init)=>{
        assert.equal(url,'http://127.0.0.1:41283/v1/presence')
        if(init.body)assert.deepEqual(Object.keys(JSON.parse(init.body)).sort(),['id','open'])
        return fetch(url,{...init,headers:{...init.headers,Origin:origin}})
    }
})
vm.runInContext(readFileSync('../Companion/companion.js','utf8'),context)
async function run(){
    tabs=[{active:true,url:'https://dataannotation.tech.example.invalid/'}]
    await chrome.runtime.onInstalled.run()
    assert.match(status,/Connected · No DataAnnotation tab/)
    await wait()
    const first=session.id
    tabs.push({active:false,url:'https://app.dataannotation.tech/workers/tasks/private'})
    await chrome.action.onClicked.run()
    assert.match(status,/Connected · DataAnnotation tab open/)
    await wait()
    tabs.pop()
    chrome.tabs.onRemoved.run()
    await vm.runInContext('job',context)
    assert.equal(first,session.id)
    assert.match(status,/Connected · No DataAnnotation tab/)
}
run().catch(err=>{console.error(err);process.exitCode=1})
