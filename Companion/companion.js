'use strict'
// No content scripts or browsing history. Only ask about matching tabs
// when Lapdesk's optional companion receiver is responding on this PC.
const endpoint = 'http://127.0.0.1:41283/v1/presence'
async function post(body) {
    const response = await fetch(endpoint, {
        method:'POST', headers:{'X-Lapdesk-Companion':'1','Content-Type':'application/json'},
        body, credentials:'omit', redirect:'error', referrerPolicy:'no-referrer',
        cache:'no-store', signal:AbortSignal.timeout(2500)
    })
    if(!response.ok) throw Error('Companion unavailable')
    return response
}
async function check() {
    let status = 'Open Lapdesk and choose Browser extension in Settings.'
    try {
        if((await (await post('')).text()) !== 'Lapdesk companion 1') throw Error('Wrong receiver')
        const {id = crypto.randomUUID().replaceAll('-','')} = await chrome.storage.session.get('id')
        await chrome.storage.session.set({id})
        const open = (await chrome.tabs.query({url:'https://*.dataannotation.tech/*'})).length > 0
        await post(JSON.stringify({id,open}))
        status = open ? 'Connected · DataAnnotation tab open' : 'Connected · No DataAnnotation tab found'
    } catch { /* Lapdesk may be closed or the option may be off. */ }
    await chrome.action.setTitle({title:'Lapdesk Companion · '+status})
}
// Serialize updates so closing the last tab cannot race an earlier check.
let job = null, again = false
function refresh() {
    if(job) { again=true; return job }
    job = (async()=>{
        do { again=false; await check() } while(again)
    })().finally(()=>{job=null})
    return job
}
async function setup() {
    await chrome.alarms.create('presence',{periodInMinutes:0.5})
    await refresh()
}
chrome.runtime.onInstalled.addListener(setup)
chrome.runtime.onStartup.addListener(setup)
chrome.alarms.onAlarm.addListener(alarm=>{if(alarm.name==='presence') refresh()})
chrome.action.onClicked.addListener(refresh)
// Only navigation or closing a tab can change the answer between heartbeats.
chrome.tabs.onUpdated.addListener((id,change)=>{if(change.status==='complete') refresh()})
chrome.tabs.onRemoved.addListener(()=>refresh())
