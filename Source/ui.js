'use strict'
const $=id=>document.getElementById(id)
const esc=x=>String(x).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
const session="SESSION_TOKEN"
const moneyFormat=new Intl.NumberFormat('en-US',{style:'currency',currency:'USD'})
const money=n=>n==null?'—':moneyFormat.format(n/100)
const human=d=>new Date(d+'T12:00:00').toLocaleDateString('en-US',{year:'numeric',month:'short',day:'numeric'})
const amount=n=>Math.floor(n/60)+'h '+n%60+'m &nbsp;·&nbsp; '+n+' min'
const ruleName=r=>r==='31'?'31 seconds or more rounds up':'Nearest minute, exact ties to even'
const selected=()=>db.profiles[db.selected]
const fmtWhen=t=>new Date(t).toLocaleString('en-US',{dateStyle:'medium',timeStyle:'medium'})
let db,resumed=false,day=new Date(Date.now()),busy=false,last='',timeout,latestBackup,latestTick
function message(t){
    if($('modal').open){$('formError').textContent=t;return}
    $('msg').textContent=t
    clearTimeout(timeout)
    timeout=setTimeout(()=>$('msg').textContent='',4500)
}
function revealSaveFailure(){
    // A native reminder closes when clicked. Make its retry controls and
    // the actual error visible if a background save then failed.
    if(typeof showSaveFailure==='function')showSaveFailure(session).catch(()=>{})
}
async function commit(fn,success='',restore=false){
    if(busy)return
    busy=true
    const old=JSON.stringify(db),oldDay=day
    try{
        const result=fn()
        assertFocus(db)
        await writeState(db,restore)
        $('modal').close()
        if(success)message(typeof success==='function'?success(result):success)
        if(!restore&&db.plan?.preferences?.celebrate&&!db.hidePlanner){
            try{PlanUI.celebrate(old)}catch{ /* A planner alert never rolls back a saved lap. */ }
        }
        return true
    }catch(e){
        db=JSON.parse(old)
        day=oldDay
        const reason=e.message||String(e)
        if(e instanceof Error)message(reason)
        else alert('Changes were not saved. '+reason)
    }finally{busy=false;draw()}
}
function dialog(title,body,action,fn,wide=false){
    const modal=$('modal')
    if(modal.open)modal.close()
    $('msg').textContent=''
    modal.className=wide?'wide':''
    $('form').innerHTML='<h2>'+esc(title)+'</h2>'+body+'<div role="alert" class="error" id="formError"></div><div class="line"><button type="button" id="cancel">'+(action?'Cancel':'Close')+'</button>'+(action?'<button class="mint" id="confirm">'+action+'</button>':'')+'</div>'
    $('cancel').onclick=()=>modal.close()
    $('form').onsubmit=e=>{e.preventDefault();if(fn&&!busy)fn()}
    modal.showModal()
    wakeTasks()
}
// Notes live on the project profile, separate from financial snapshots.
const noteLimit=512*1024,utf8=new TextEncoder()
let editor=null
// A native timer records the stop even if WebView is suspended. Reconcile
// just the matching draft, leaving the open Notes editor and its text alone.
let checkingIdle=false,idleIssue=''
function mergeIdle(state,event){
    if(!event||state.open!==event.p)return false
    const lap=state.laps[event.i]
    if(!lap?.draft||lap.idleStop||lap.p!==event.p||lap.s!==event.s||!Number.isSafeInteger(event.e)||event.e<=lap.s)return false
    lap.e=event.e
    if(event.minutes===0)lap.deadlineStop=true
    else{delete lap.deadlineStop;lap.idleStop=event.minutes}
    idleIssue=''
    day=new Date(event.e-1)
    return true
}
async function writeState(next,restore=false,clear=null){
    const payload=JSON.stringify(next)
    const event=clear===null?await persist(session,payload,restore):await clearLapHistory(session,payload,clear)
    return mergeIdle(next,event)
}
function autoStoppedLap(){
    const lap=db.laps.at(-1)
    return lap?.draft&&lap.p===db.open&&lap.idleStop&&lap.e!=null?lap:null
}
// A return is a question only. Validate both its serial and the exact
// stopped draft again after any queued save, even for a native button.
let resumeOffer=null,resumeWriting=false
function matchesResume(event,now=Date.now()){
    const lap=autoStoppedLap()
    return !!lap&&db.idleMinutes>0&&db.resumePrompt&&!lap.deadlineStop&&!lap.reviewIdle&&
        !taskComplete(selected(),now)&&!running(db)&&!selected().archived&&
        event.p===db.open&&event.i===db.laps.length-1&&lap.s===event.s&&lap.e===event.e&&
        lap.idleStop===event.minutes&&(lap.resumeAt||0)===event.until&&now>=Math.max(lap.e,event.until)
}
function presentResume(now){
    if(!resumeOffer)return
    const box=$('resumeAlert')
    if(!matchesResume(resumeOffer.event,now)){
        resumeOffer=null
        if(box.hidePopover&&box.matches(':popover-open'))box.hidePopover()
        box.hidden=true
        return
    }
    const host=$('noteWindow').open?$('noteWindow'):$('modal').open?$('modal'):document.body
    if(box.parentNode!==host)host.append(box)
    box.hidden=false
    if(box.showPopover&&!box.matches(':popover-open'))box.showPopover()
}
function askResume(id,event){
    if(!db||busy||taskWriting||editor?.writing||resumeWriting||!event||event.minutes<=0)return
    if(running(db)&&!event.until&&mergeIdle(db,event))draw()
    if(!matchesResume(event)||resumeOffer&&id<resumeOffer.id)return
    if(resumeOffer?.id!==id){
        resumeOffer={id,event}
        showIdleStatus()
        $('resumeName').textContent=db.projects[event.p]
        $('resumeEnd').textContent='Stopped '+fmtWhen(event.e)+' · '+exact(event.e-event.s)
        $('resumeError').textContent=''
    }
    presentResume(Date.now())
    if(typeof showResume==='function')showResume(session,id).catch(()=>{
        $('resumeError').textContent='Windows reminder unavailable. Use the buttons here.'
    })
}
function showWorkTimer(){
    $('workTab').click()
    if(!editor&&!$('modal').open&&!running(db)){
        if(db.open===null&&db.projects.length)$('project').focus()
        else $('toggle').focus()
    }
}
async function answerResume(id,action,at=Date.now()){
    if(!resumeOffer||resumeOffer.id!==id||resumeWriting||![6,2,4].includes(action))return
    if(busy||taskWriting||editor?.closing){
        setTimeout(()=>answerResume(id,action,at),100)
        return
    }
    const event=resumeOffer.event
    resumeWriting=true
    const apply=async e=>{
        if(resumeOffer?.id!==id||!matchesResume(event)||!matchesResume(event,at))return false
        busy=true
        if(e)e.writing=true
        try{
            const next=JSON.parse(JSON.stringify(db)),lap=next.laps[event.i]
            delete lap.resumeAt
            if(action===6)toggleLap(next,at)
            else if(action===2)lap.resumeAt=at+2*minuteMS
            else lap.reviewIdle=true
            assertFocus(next)
            await writeState(next)
            db=next
            day=new Date(action===6?at:event.e-1)
            return true
        }catch(err){
            $('resumeError').textContent='Could not save your choice. The clock is still stopped. '+(err.message||String(err))
            revealSaveFailure()
            return false
        }finally{busy=false}
    }
    let done
    try{
        done=editor?await queueNotes(apply):await apply()
    }finally{
        resumeWriting=false
        draw()
    }
    if(done&&action===4){
        if(editor)await finishNotes()
        showWorkTimer()
        if(!editor&&!$('modal').open)$('reviewLaps').focus({preventScroll:true})
    }
}
$('resumeYes').onclick=()=>answerResume(resumeOffer?.id,6)
$('resumeLater').onclick=()=>answerResume(resumeOffer?.id,2)
$('resumeExit').onclick=()=>answerResume(resumeOffer?.id,4)

function reviewEntry(lap){
    const box=$('reviewLaps')
    box.hidden=!lap?.reviewIdle
    if(box.hidden){box.replaceChildren();return}
    box.tabIndex=-1
    const rows=db.laps.filter(l=>l.p===db.open&&l.draft&&l.e!=null)
    box.innerHTML='<div class="line"><h2>Review this entry</h2><b>'+exact(rows.reduce((t,l)=>t+l.e-l.s,0))+'</b></div>'+
        '<small>The clock is stopped. Choose Save project above when you’re ready to close this entry.</small>'+
        '<ol>'+rows.map(l=>'<li><div class="line"><span>'+esc(fmtWhen(l.s))+' – '+
            esc(localDate(l.s)===localDate(l.e)?new Date(l.e).toLocaleTimeString('en-US'):fmtWhen(l.e))+
            (l.idleStop?' · Auto-stop':'')+'</span><b>'+exact(l.e-l.s)+'</b></div></li>').join('')+'</ol>'
}

function showIdleStatus(){
    const live=running(db)
    if(!live)idleIssue=''
    const lastLap=autoStoppedLap()
    reviewEntry(lastLap)
    let text=idleIssue
    if(lastLap){
        const mins=lastLap.idleStop
        const end=new Date(lastLap.e).toLocaleTimeString('en-US')
        text='Lap stopped at '+end+' on '+human(localDate(lastLap.e))+'. Your time includes the '+(mins===1?'last minute':'last '+mins+' minutes')+' without input.'
    }
    if(lastLap?.resumeAt>Date.now())text+=' Reminder snoozed until '+new Date(lastLap.resumeAt).toLocaleTimeString('en-US')+'.'
    if(db.open!=null&&taskComplete(selected())){
        text=(db.laps.at(-1)?.draft&&db.laps.at(-1)?.deadlineStop?'Lap stopped at the task deadline. ':'Task complete. ')+
            'Review your time and choose Save project to close this entry.'
    }
    for(const id of ['idleAlert','idleInNotes']){
        const banner=$(id)
        banner.hidden=!text
        banner.classList.toggle('problem',!!idleIssue)
        banner.textContent=text
    }
}
async function syncIdle(){
    if(!db||busy||editor?.writing||(!db.idleMinutes&&!selected()?.task)||checkingIdle||!running(db))return
    const lap=running(db)
    checkingIdle=true
    try{
        const update=await idleStatus(session)
        if(busy||editor?.writing||running(db)!==lap)return
        if(mergeIdle(db,update?.stop)){draw();return}
        const issue=update?.issue||''
        if(issue!==idleIssue){idleIssue=issue;showIdleStatus()}
    }catch(err){
        if(running(db)===lap){
            idleIssue='Could not check the automatic stop. Check the timer and stop manually if needed.'
            showIdleStatus()
        }
    }finally{checkingIdle=false}
}

function noteClock(){
    if(!editor)return
    const lap=running(db)
    $('noteTimer').hidden=!lap
    if(lap)$('noteClock').textContent=duration(Math.max(0,Date.now()-lap.s))
}
function noteIndicators(){
    const text=$('noteText').value
    const bytes=utf8.encode(text).length
    const words=text.match(/\S+/gu)?.length??0
    $('wordCount').textContent=words.toLocaleString('en-US')+(words===1?' word':' words')
    $('noteCapacity').value=bytes
    $('noteSize').textContent=(bytes/1024).toLocaleString('en-US',{maximumFractionDigits:2})+' / 512 KB'
    $('noteSize').title=bytes.toLocaleString('en-US')+' of 524,288 UTF-8 bytes'
    editor.over=bytes>noteLimit
    $('noteCapacity').classList.toggle('over',editor.over)
    $('noteDone').disabled=editor.over||editor.closing
    const changed=text!==(db.profiles[editor.p].notes??'')
    $('noteState').textContent=editor.writing?'Saving…':changed?'Unsaved changes':text?'Saved locally':'Autosave on'
    const problem=editor.over?'Over the limit by '+(bytes-noteLimit).toLocaleString('en-US')+' bytes. Shorten your notes before saving. The previous copy is safe.':editor.problem
    $('noteWarning').textContent=problem
    $('noteWarning').hidden=!problem
    $('noteDiscard').hidden=!changed||!problem||editor.writing
}
function queueNotes(op){
    const e=editor
    // A stop request and an autosave can arrive during the same disk write.
    // Always start from the latest successfully saved records.
    e.queue=e.queue.then(async()=>{
        if(editor!==e)return false
        try{return await op(e)}
        catch(err){
            e.problem=err.message||String(err)
            return false
        }finally{
            e.writing=false
            if(editor===e)noteIndicators()
        }
    })
    return e.queue
}
function flushNotes(){
    clearTimeout(editor.idle);clearTimeout(editor.deadline);editor.deadline=null
    return queueNotes(async e=>{
        if(e.over)return false
        const profile=db.profiles[e.p],text=$('noteText').value
        if(text===(profile.notes??''))return true
        if(utf8.encode(text).length>noteLimit)return false
        e.writing=true
        noteIndicators()
        const next={...db,profiles:db.profiles.slice()}
        next.profiles[e.p]={...profile,notes:text}
        let stopped
        try{stopped=await writeState(next)}
        catch(err){throw Error('Could not save notes. Your text is still here. '+(err.message||String(err)))}
        db=next
        if(stopped||autoStoppedLap())draw()
        e.problem=''
        markNotes()
        return true
    })
}
function whenText(point){
    const shifted=new Date(point.time+point.offset*60000).toISOString()
    const clock=shifted.slice(11,point.time%1000?23:19)
    const zone='UTC'+utcOffset(point.offset).replace('-','−')
    return human(shifted.slice(0,10))+' · '+clock+' '+zone
}
function intervalText(pair){
    const a=pair.start,b=pair.end
    const sameZone=a.offset===b.offset,as=whenText(a),bs=whenText(b)
    const text=sameZone&&as.split(' · ')[0]===bs.split(' · ')[0]?
        as.split(' UTC')[0]+' – '+bs.split(' · ')[1]:as+' – '+bs
    return text+'  ('+exact(b.time-a.time)+')'
}
function displayChanges(){
    const list=db.profiles[editor.p].lapChanges??[]
    $('changeTab').textContent='Lap change log ('+list.length+')'
    $('clearChangeLog').hidden=!list.length
    let html=''
    for(const change of [...list].reverse()){
        const action=change.kind==='add'?'Lap added':change.kind==='edit'?'Lap edited':'Lap deleted'
        html+='<article class="changeRecord"><div class="changeTitle"><b>'+action+'</b><small>'+esc(whenText(change.recorded))+'</small></div>'
        if(change.before)html+='<div class="changeRange"><span>'+(change.after?'Before':'Removed')+'</span>'+esc(intervalText(change.before))+'</div>'
        if(change.after)html+='<div class="changeRange"><span>'+(change.before?'After':'Added')+'</span>'+esc(intervalText(change.after))+'</div>'
        const rate=change.rateChange
        if(rate)html+='<div class="changeRange"><span>Pay rate</span>'+esc(human(rate.date))+' · '+money(rate.before)+'/hr → '+money(rate.after)+'/hr</div>'
        html+='<p class="reasonText">'+esc(change.explanation)+'</p></article>'
    }
    $('changes').innerHTML=html||'<p class="empty">Your explanations for manual lap changes will appear here.</p>'
}
function selectPane(changes){
    $('personalPane').hidden=changes
    $('changePane').hidden=!changes
    $('personalTab').setAttribute('aria-pressed',String(!changes))
    $('changeTab').setAttribute('aria-pressed',String(changes))
    if(changes){
        displayChanges()
        $('changes').scrollTop=0
    }
}
$('personalTab').onclick=()=>{selectPane(false);$('noteText').focus()}
$('changeTab').onclick=async()=>{
    const e=editor
    if(!e||e.closing||!$('changePane').hidden)return
    if(await flushNotes()&&editor===e&&!e.closing)selectPane(true)
}
$('clearChangeLog').onclick=async()=>{
    if(!editor||editor.closing||editor.writing)return
    const p=editor.p,changes=db.profiles[p].lapChanges
    if(!changes?.length||!confirm('Delete the entire lap change log for “'+db.projects[p]+'” ('+changes.length+(changes.length===1?' entry':' entries')+')? Regular notes, laps, earnings and the financial log will stay intact. Earlier backups may still contain this history.'))return
    $('clearChangeLog').disabled=true
    await queueNotes(async e=>{
        e.writing=true
        noteIndicators()
        const next={...db,profiles:db.profiles.slice()}
        next.profiles[p]={...db.profiles[p],lapChanges:[]}
        try{await writeState(next,false,p)}
        catch(err){throw Error('Could not delete the log. '+String(err))}
        db=next
        if(autoStoppedLap())draw()
        e.problem=''
        displayChanges()
        markNotes()
    })
    $('clearChangeLog').disabled=false
}

function markNotes(){
    const note=selected()?.notes||selected()?.lapChanges?.length
    $('notes').classList.toggle('hasNotes',!!note)
    $('notes').title=note?'View or edit this project’s notes':'Add project notes'
}
async function openNotes(p){
    if(busy||editor||!db.profiles[p]||(db.open!=null&&db.open!==p))return
    const win=$('noteWindow')
    editor={p,queue:Promise.resolve(),writing:false,closing:false,problem:'',over:false}
    $('noteTitle').textContent=db.projects[p]
    $('changeTab').textContent='Lap change log ('+(db.profiles[p].lapChanges?.length??0)+')'
    selectPane(false)
    $('noteText').value=db.profiles[p].notes??''
    $('noteText').readOnly=true
    $('stopNoteLap').disabled=false
    win.showModal()
    wakeTasks()
    $('noteText').focus()
    $('noteText').setSelectionRange(0,0)
    $('noteText').scrollTop=0
    noteIndicators()
    noteClock()
    try{
        await setNotesOpen(session,true)
        if(editor)$('noteText').readOnly=false
    }catch(err){
        win.close()
        editor=null
        message('Cannot open notes. '+err)
    }
}
async function finishNotes(discard=false){
    const e=editor
    if(!e||e.closing)return
    if(discard&&!confirm('Discard your unsaved changes and keep the last saved notes?'))return
    e.closing=true
    clearTimeout(e.idle);clearTimeout(e.deadline)
    $('noteText').readOnly=true
    $('noteDone').disabled=true
    $('stopNoteLap').disabled=true
    try{
        if(discard)await e.queue
        else if(!await flushNotes())return
        await setNotesOpen(session,false)
        $('noteWindow').close()
        $('noteText').value=''
        $('changes').replaceChildren()
        editor=null
    }catch(err){
        e.problem='Could not close notes. '+String(err)
    }finally{
        if(editor===e){
            e.closing=false
            $('noteText').readOnly=false
            $('stopNoteLap').disabled=false
            noteIndicators()
            $('noteText').focus()
        }
    }
}
$('notes').onclick=()=>openNotes(db.selected)
$('noteText').oninput=()=>{
    if(!editor||editor.closing)return
    editor.problem=''
    noteIndicators()
    clearTimeout(editor.idle)
    editor.idle=setTimeout(flushNotes,1000)
    if(!editor.deadline)editor.deadline=setTimeout(flushNotes,10000)
}
$('noteWindow').onkeydown=event=>{
    if(event.ctrlKey&&event.key.toLowerCase()==='s'){
        event.preventDefault()
        if(editor&&!editor.closing)flushNotes()
    }
}
$('noteWindow').oncancel=event=>{event.preventDefault();finishNotes()}
$('noteDone').onclick=()=>finishNotes()
$('noteDiscard').onclick=()=>finishNotes(true)
$('stopNoteLap').onclick=()=>{
    if(!editor||editor.closing||!running(db))return
    const now=Date.now()
    $('stopNoteLap').disabled=true
    queueNotes(async e=>{
        if(!running(db))return
        const next={...db,laps:db.laps.map(l=>l.e==null?{...l}:l)}
        toggleLap(next,now)
        assertFocus(next)
        try{await writeState(next)}
        catch(err){throw Error('Lap is still running. Could not save the stop. '+String(err))}
        db=next
        day=new Date(now)
        draw()
        noteClock()
    }).then(()=>{$('stopNoteLap').disabled=false})
}

function manageProjects(archived=db.selected==null&&db.projects.length>0,notice=''){
    if(db.open!=null||busy)return
    const laps=db.projects.map(()=>0)
    for(const l of db.laps)laps[l.p]++
    const groupOf=prof=>prof.archived?true:taskComplete(prof)?'complete':false
    const body='<div class="switcher projectTabs" role="group" aria-label="Project status">'+
        '<button type="button" id="activeList">Active</button><button type="button" id="completeList">Complete</button>'+
        '<button type="button" id="archiveList">Archived</button></div>'+
        '<p id="projectHelp" class="hint"></p>'+
        (db.projects.length>5?'<input id="findProject" type="search" placeholder="Find a project" aria-label="Find a project">':'')+
        '<div id="roster"></div><div role="status" id="rosterStatus">'+esc(notice)+'</div>'
    dialog('Manage projects',body,null,null,true)
    function list(){
        for(const [id,title,group] of [['activeList','Active',false],['completeList','Complete','complete'],['archiveList','Archived',true]]){
            $(id).setAttribute('aria-pressed',String(archived===group))
            $(id).textContent=title+' ('+db.profiles.filter(profile=>groupOf(profile)===group).length+')'
        }
        $('projectHelp').textContent=archived==='complete'?'Choose Edit details and set Status to Active to reopen a project.':
            archived?'Restore a project to show it in the dropdown again.':'Edit details to set a task timer or mark a project complete. Archiving hides it and turns off reminders.'
        const search=$('findProject')?.value.trim().toLocaleLowerCase()||''
        let html=''
        db.projects.forEach((n,p)=>{
            const prof=db.profiles[p]
            if(groupOf(prof)!==archived||!n.toLocaleLowerCase().includes(search))return
            const pay=prof.rate==null?'Pay not set':money(sumBook(prof.book).gross)+' earned'
            const completed=taskComplete(prof)?'<small class="completionLine">'+esc(completionText(prof))+'</small>':''
            html+='<article class="manageRow"><div class="manageInfo"><b>'+esc(n)+'</b>'+
                (p===db.selected?'<span class="badge">Selected</span>':'')+
                '<small>Started '+human(prof.date)+' &nbsp;·&nbsp; '+laps[p]+(laps[p]===1?' lap':' laps')+' &nbsp;·&nbsp; '+pay+'</small>'+completed+'</div>'+
                '<div class="manageActions">'+(archived===true?'':'<button type="button" class="flat" data-details="'+p+'">Edit details</button>')+'<button type="button" class="flat" data-notes="'+p+'">Notes</button><button type="button" class="flat" data-history="'+p+'">Project log</button>'+
                '<button type="button" class="changeArchive" data-archive="'+p+'">'+ (archived===true?'Restore':'Archive')+'</button>'+
                '<button type="button" class="danger" data-remove="'+p+'">Delete</button></div></article>'
        })
        $('roster').innerHTML=html||'<p class="manageEmpty">'+(search?'No projects match your search.':archived==='complete'?'No completed projects.':archived?'No archived projects.':'No active projects.')+'</p>'
    }
    function switchList(flag){
        archived=flag
        if($('findProject'))$('findProject').value=''
        $('rosterStatus').textContent=''
        list()
    }
    $('roster').refresh=list
    $('completeList').onclick=()=>switchList('complete')
    $('activeList').onclick=()=>switchList(false)
    $('archiveList').onclick=()=>switchList(true)
    if($('findProject'))$('findProject').oninput=list
    $('roster').onclick=async event=>{
        const button=event.target.closest('button')
        if(!button||busy)return
        const {archive,remove,history,notes,details}=button.dataset
        if(details!==undefined)return projectForm('edit',+details,done=>manageProjects(done?'complete':false))
        if(notes!==undefined)return openNotes(+notes)
        if(history!==undefined)return showLog(+history,()=>manageProjects(archived))
        if(remove!==undefined)return confirmRemoval(+remove,archived)
        if(archive!==undefined){
            const p=+archive,n=db.projects[p]
            if(await commit(()=>setArchived(db,p,archived!==true))){
                manageProjects(archived,n+(archived===true?' restored to the dropdown.':' archived. You can restore it under Archived.'))
            }
        }
    }
    list()
}
function confirmRemoval(p,archived){
    const name=db.projects[p],profile=db.profiles[p]
    const laps=db.laps.filter(l=>l.p===p).length,logs=db.log.filter(e=>e.p===p).length
    const body='<div class="removeSummary"><b>'+esc(name)+'</b><small>'+laps+(laps===1?' lap':' laps')+' &nbsp;·&nbsp; '+logs+(logs===1?' log entry':' log entries')+
        (profile.rate==null?'':' &nbsp;·&nbsp; '+money(sumBook(profile.book).gross)+' earned')+'</small></div>'+
        '<p>This permanently removes the project, its notes, lap change log, laps, earnings and log entries from your current records.</p>'+
        '<p class="info">Lapdesk will save a full backup before deleting. Existing backups and exported CSV files will stay on your PC.</p>'
    dialog('Delete project?',body,'Delete project',async()=>{
        if(db.projects[p]!==name)return message('The project list has changed. Select the project again.')
        if(await commit(()=>deleteProject(db,p))){
            manageProjects(archived,name+' deleted. The recovery copy is in Backups.')
        }
    })
    $('confirm').className='confirmDelete'
    $('cancel').onclick=()=>manageProjects(archived)
    $('cancel').focus()
}
$('manage').onclick=()=>manageProjects()

const saveNotice=logged=>logged?'Project saved and logged. You can now switch projects or close Lapdesk.':'Project saved. Reportable minutes and earnings are unchanged.'
function projectForm(mode,p=db.selected,back=null){
    const fresh=mode==='new',prof=fresh?null:db.profiles[p]
    const legacy=!fresh&&prof.rate==null
    const opened=Date.now(),today=localDate(opened),done=taskComplete(prof,opened)
    const first=localDate(db.laps.filter(l=>l.p===p).reduce((t,l)=>Math.min(t,l.s),opened))
    const prior=prof?.task?.dueAt>opened?prof.task:null
    const mins=prior?(prior.dueAt-prior.acceptedAt)/minuteMS:0
    const taskFields=mode!=='save'
    const field=(id,label,v,max)=>'<label>'+label+'<input id="'+id+'" type="number" min="0" step="1" max="'+max+'" placeholder="0" value="'+(v||'')+'"></label>'
    const status=!fresh&&taskFields?'<label class="statusField">Status<select id="taskState"><option value="active">Active</option><option value="complete">Complete</option></select></label>':''
    const task=taskFields?'<div id="taskConfig"><label class="idleSwitch" for="taskEnabled">Task duration timer <input type="checkbox" role="switch" id="taskEnabled"></label>'+
        '<small id="taskOptional">Optional. Your paid time comes only from laps.</small>'+
        '<div id="taskFields" hidden><div class="taskUnits">'+field('taskDays','Days',Math.floor(mins/1440),365000)+field('taskHours','Hours',Math.floor(mins/60)%24,8760000)+field('taskMinutes','Minutes',mins%60,59)+'</div>'+
        '<label id="acceptedLabel" for="acceptedAt">Accepted at <button id="acceptNow" type="button" class="flat">Use now</button></label>'+
        '<input type="datetime-local" id="acceptedAt" step="1" min="1970-01-01T00:00" required>'+
        '<small>Counts continuously from acceptance, including breaks. Keep Lapdesk open or minimized for reminders. The countdown appears below 6 hours.</small></div></div>'+
        '<p id="completedHelp" class="info" hidden></p>':''
    const body=(fresh?'<label>Project name<input id="name" required maxlength="120" autofocus placeholder="e.g. Response review"></label>':
        '<div class="projectIdentity"><strong>'+esc(db.projects[p])+'</strong>'+status+'</div>')+
        '<div class="projectMeta"><label>Starting date<input id="beginDate" type="date" required min="1970-01-01" max="'+(fresh?today:first)+'" value="'+(prof?.date??today)+'"></label>'+
        '<label>Hourly pay (USD)<input type="number" id="rate" required min="0" max="99999.99" step="0.01" placeholder="25.00" value="'+decimal(prof?.rate)+'"></label></div>'+
        (legacy?'<p class="info">This rate will apply to earlier laps with no recorded pay when you save the project.</p>':
        fresh?'<p class="hint">Press Start lap when you begin paid work.</p>':
        '<p class="hint">New rates apply to new work dates. Use Edit on a lap to correct a saved day’s rate.</p>')+task
    dialog(fresh?'Add project':legacy?'Set up project pay':'Edit project details',body,
        fresh?'Add & open':mode==='save'?'Save project':legacy&&!back?'Open project':'Save details',async()=>{
            const date=$('beginDate').value,now=Date.now()
            let rate,timer=null
            const complete=$('taskState')?.value==='complete'
            try{
                rate=rateCents($('rate').value)
                if(taskFields&&!complete&&$('taskEnabled').checked){
                    const total=Number($('taskDays').value)*1440+Number($('taskHours').value)*60+Number($('taskMinutes').value)
                    const accepted=$('acceptedAt').value
                    const start=prior&&accepted===originalTime?prior.acceptedAt:+new Date(accepted)
                    if(!Number.isSafeInteger(start)||stamp(start).slice(0,19)!==(accepted.length===16?accepted+':00':accepted))throw Error('Enter a valid local acceptance date and time.')
                    if(start>now)throw Error('The acceptance time cannot be in the future.')
                    timer=makeTask(start,total)
                    if(timer.dueAt<=now)throw Error('This duration has already elapsed. Check the acceptance time and duration or turn the timer off.')
                    if(prior&&prior.acceptedAt===start&&prior.dueAt===timer.dueAt)timer=db.profiles[p].task
                }
            }catch(e){return message(e.message)}
            const n=fresh?$('name').value.trim():''
            if(fresh){
                const match=db.projects.findIndex(x=>x.toLowerCase()===n.toLowerCase())
                if(match>=0&&db.profiles[match].archived)return message('That name is archived. Restore it in Manage projects or choose another name.')
                if(!n||match>=0)return message('Enter a unique project name.')
            }
            if(await commit(()=>{
                if(fresh){
                    const i=db.projects.push(n)-1
                    const profile={date,rate,book:{}}
                    if(timer)profile.task=timer
                    db.profiles.push(profile)
                    begin(db,i)
                }else{
                    const profile=db.profiles[p]
                    Object.assign(profile,{date,rate})
                    if(mode==='save')return saveProject(db,now)
                    setProjectState(profile,complete,timer,now)
                    if(legacy&&!complete&&!back&&db.open==null)begin(db,p)
                }
            },mode==='save'?saveNotice:complete?'Project marked complete.':done?'Project active again.':'')){
                if(back)back(complete)
            }
        })
    $('modal').classList.add('projectDialog')
    if(back)$('cancel').onclick=()=>back(done)
    if(!taskFields)return
    $('acceptedAt').value=stamp(prior?.acceptedAt??opened).slice(0,19)
    const originalTime=$('acceptedAt').value
    $('taskEnabled').checked=!!prior
    const useNow=()=>{$('acceptedAt').value=stamp(Date.now()).slice(0,19)}
    $('acceptNow').onclick=useNow
    function update(){
        const complete=$('taskState')?.value==='complete'
        const enabled=$('taskEnabled').checked&&!complete
        $('taskConfig').hidden=complete
        $('completedHelp').hidden=!complete
        $('completedHelp').textContent=done?
            (prof.completion==='expired'?'The deadline passed. ':'')+'Choose Active to reopen. You can set a new timer or leave it off.':
            'Completing a project stops reminders and prevents new laps. You can change the status back to Active later.'
        $('taskFields').hidden=!enabled
        $('taskOptional').hidden=enabled
        for(const input of $('taskFields').querySelectorAll('input'))input.disabled=!enabled
    }
    if($('taskState')){
        $('taskState').value=done?'complete':'active'
        $('taskState').onchange=update
    }
    $('taskEnabled').onchange=()=>{
        if($('taskEnabled').checked&&!prior)useNow()
        update()
    }
    update()
}
$('finishProject').onclick=()=>{
    if(busy||db.open!=null||db.selected==null||taskComplete(selected()))return
    const p=db.selected
    dialog('Mark project complete?','<p class="taskConfirmName">'+esc(db.projects[p])+'</p><p class="info">This stops reminders and prevents new laps. Your saved work stays available. To reopen, choose Edit details and change Status to Active.</p>','Mark complete',()=>{
        commit(()=>setProjectState(db.profiles[p],true,null,Date.now()),'Project marked complete.')
    })
    $('cancel').focus()
}
$('new').onclick=()=>{if(db.open==null)projectForm('new')}
$('details').onclick=()=>{if(db.open==null)projectForm('edit')}
$('settings').onclick=()=>{
    const body='<div class="switcher" role="group" aria-label="Settings section"><button id="timerPrefs" type="button" aria-pressed="true">Timer</button><button type="button" aria-pressed="false" id="daPrefs">DataAnnotation</button></div>'+
        '<div id="timerSettings"><div class="idleSettings"><label for="idleEnabled" class="idleSwitch"><span>Stop after inactivity</span><input id="idleEnabled" type="checkbox" role="switch"></label>'+
        '<div id="limitRow"><label for="idleLimit">No mouse or keyboard input for</label><div class="pair">'+
        '<input id="idleLimit" required type="number" min="1" max="1440" step="1" aria-describedby="idlePolicy"><span id="idleUnit">minutes</span></div></div>'+
        '<p class="hint" id="idlePolicy"></p>'+
        '<label id="resumeRow" class="idleSwitch">Ask to resume when I return<input id="resumeEnabled" type="checkbox" role="switch"></label></div>'+
        '<div class="idleSettings traySettings"><label for="trayEnabled" class="idleSwitch"><span>Minimize to system tray</span><input id="trayEnabled" type="checkbox" role="switch"></label>'+
        '<small>Click the green clock near the Windows clock to reopen Lapdesk. Look under Show hidden icons if needed.</small></div>'+
        '<div class="idleSettings traySettings"><label class="idleSwitch">Show Make Ends Meet tab<input type="checkbox" id="plannerEnabled" role="switch"></label>'+
        '<small>Optional monthly planner. Hiding it also hides goal progress, bill dates and celebrations. Your plan stays saved.</small></div>'+
        '<label>Daily rounding per project<select id="rule"><option value="even">Nearest minute · exact ties to even</option><option value="31">Round up at 31 seconds</option></select></label>'+
        '<p class="hint">Daily totals are rounded once per project. Saved days keep their rule.</p></div>'+
        '<div id="daSettings" hidden><h3>Are you working?</h3><p class="hint">Remind me when DataAnnotation is open and my clock is stopped. I’ll choose when to start a lap.</p>'+
        '<label>Detect DataAnnotation<select id="daMode"><option value="off">Off</option><option value="titles">Browser window titles</option><option value="extension">Browser extension · Chrome or Edge</option></select></label>'+
        '<p class="info" id="daHelp"></p><div class="idleSettings" id="daSchedule">'+
        '<label for="daInterval">Ask every</label><div class="pair"><input type="number" min="1" max="1440" step="1" required id="daInterval"> minutes</div></div>'+
        '<div id="daCheck"><span id="daState" role="status"></span><button type="button" id="daTest" hidden>Test pop-up</button></div>'+
        '<small id="daPolicy">Keep Lapdesk open or minimized. A lost match pauses the wait. A full interval without a match resets it. The return prompt takes priority after an inactivity stop.</small></div>'
    dialog('Settings',body,'Save',()=>{
        const rule=$('rule').value
        const minutes=$('idleEnabled').checked?$('idleLimit').valueAsNumber:0
        if($('idleEnabled').checked&&(!Number.isInteger(minutes)||minutes<1||minutes>1440))return message('Choose a whole number from 1 to 1,440 minutes.')
        const tray=$('trayEnabled').checked
        const hidePlanner=!$('plannerEnabled').checked
        const daMode=$('daMode').value,daInterval=daMode==='off'?db.daInterval:$('daInterval').valueAsNumber
        const resumePrompt=$('resumeEnabled').checked
        commit(()=>{Object.assign(db,{rule,idleMinutes:minutes,resumePrompt,daMode,daInterval,tray,hidePlanner})},'Settings saved.')
    })
    $('modal').classList.add('settingsDialog')
    $('daMode').value=db.daMode
    $('daInterval').value=db.daInterval
    function prefs(da){
        $('timerPrefs').setAttribute('aria-pressed',String(!da))
        $('daPrefs').setAttribute('aria-pressed',String(da))
        $('timerSettings').hidden=da
        $('daSettings').hidden=!da
        $('modal').scrollTop=0
        if(da)updateDetection()
    }
    $('timerPrefs').onclick=()=>prefs(false)
    $('daPrefs').onclick=()=>prefs(true)
    $('daInterval').oninvalid=()=>prefs(true)
    $('idleLimit').oninvalid=()=>prefs(false)
    const panel=$('daSettings'),test=$('daTest')
    let request=0
    async function updateDetection(){
        if($('daSettings')!==panel||panel.hidden||!$('modal').open)return
        const mode=$('daMode').value,seq=++request
        $('daInterval').disabled=$('daSchedule').hidden=$('daPolicy').hidden=mode==='off'
        $('daHelp').textContent={
            off:'Choose a detection method and save to enable reminders. Inactivity and return prompts work separately.',
            titles:'Checks the selected tab of each browser window, even when minimized. The title must include “DataAnnotation” or “Data Annotation”. Titles are never saved. For background tabs, use the extension.',
            extension:'In Chrome or Edge, open Extensions, enable Developer mode and choose Load unpacked. Select the Companion folder from the ZIP. It checks background tabs too and sends only a yes/no result and a temporary ID to Lapdesk on this PC.'
        }[mode]
        const changed=mode!==db.daMode||mode!=='off'&&$('daInterval').valueAsNumber!==db.daInterval
        let state=changed?'Save, then reopen DataAnnotation settings to check detection.':'Reminders are off.',canTest=false
        if(!changed&&mode!=='off'){
            try{
                const report=await workStatus(session)
                state=report.text||'Checking for DataAnnotation…'
                canTest=report.canTest===true
            }catch{state='Could not check detection status.'}
        }
        if($('daSettings')!==panel||seq!==request)return
        if($('daState').textContent!==state)$('daState').textContent=state
        test.hidden=!canTest
        $('daCheck').classList.toggle('detected',canTest)
    }
    test.onclick=async()=>{
        if(test.hidden||test.disabled)return
        test.disabled=true
        try{
            await testWorkPopup(session)
            await updateDetection()
        }catch{
            if($('daSettings')===panel)$('formError').textContent='Could not request a test pop-up.'
        }finally{
            test.disabled=false
        }
    }
    $('daMode').onchange=updateDetection
    $('daInterval').oninput=updateDetection
    const poll=setInterval(()=>{
        if($('daSettings')!==panel||!$('modal').open)clearInterval(poll)
        else updateDetection()
    },3000)
    $('plannerEnabled').checked=!db.hidePlanner
    $('trayEnabled').checked=db.tray!==false
    $('rule').value=db.rule
    $('idleEnabled').checked=!!db.idleMinutes
    $('resumeEnabled').checked=db.resumePrompt
    $('idleLimit').value=db.idleMinutes||5
    function updatePolicy(){
        const on=$('idleEnabled').checked
        $('idleLimit').disabled=!on
        $('limitRow').hidden=!on
        $('resumeRow').hidden=!on
        $('idleUnit').textContent=$('idleLimit').valueAsNumber===1?'minute':'minutes'
        $('idlePolicy').textContent=on?'Input in any app resets the wait. Your lap includes the full wait.':'A lap runs until you press Stop or its task deadline arrives.'
        $('formError').textContent=''
    }
    $('idleEnabled').onchange=updatePolicy
    $('idleLimit').oninput=updatePolicy
    updatePolicy()
}
$('project').onchange=e=>{
    if(db.open!=null)return draw()
    const p=Number(e.target.value)
    commit(()=>{db.selected=p})
}
$('toggle').onclick=()=>{
    if(db.selected==null)return db.projects.length?manageProjects(true):projectForm('new')
    if(db.open==null){
        if(taskComplete(selected())||selected().rate==null)return projectForm('edit')
        return commit(()=>begin(db,db.selected))
    }
    const now=Date.now()
    commit(()=>{toggleLap(db,now);day=new Date(now)})
}
$('save').onclick=()=>{
    if(db.open==null||running(db))return
    if(selected().rate==null)return projectForm('save')
    commit(()=>saveProject(db,Date.now()),saveNotice)
}
function readClock(dateId,timeId,original){
    const date=$(dateId).value,text=$(timeId).value
    if(!date||!text)return NaN
    const [h,m,s='00']=text.split(':')
    const wall=date+'T'+h+':'+m+':'+Number(s).toFixed(3).padStart(6,'0')
    // If a DST transition repeated a clock reading, preserve the existing
    // instant when the user has not changed that field.
    if(original!=null&&stamp(original)===wall)return original
    const value=+new Date(wall)
    return Number.isFinite(value)&&stamp(value)===wall?value:NaN
}
function clockFields(label,prefix,t){
    const date=t==null?key(day):localDate(t)
    const value=t==null?'':stamp(t).slice(11)
    return '<div class="clockFields"><label>'+label+' date<input id="'+prefix+'Date" type="date" min="1970-01-01" value="'+date+'" required></label>'+
        '<label>'+label+' time<input id="'+prefix+'" type="time" step="'+(t==null?'1':'0.001')+'" value="'+value+'" required></label></div>'
}
function lapForm(kind,i=-1,previousReason='',draft=null){
    if(db.open!=null||busy)return
    const adding=kind==='add',removing=kind==='delete'
    const lap=adding?null:db.laps[i],p=adding?db.selected:lap.p
    if(p==null||!db.profiles[p])return
    const prof=db.profiles[p],date=key(day),booked=prof.book[date]
    const title=adding?'Add lap':removing?'Delete lap?':'Edit lap'
    const project=adding?'<label>Project<select id="manualProject">'+db.projects.map((n,index)=>selectable(db,index)&&!taskComplete(db.profiles[index])?'<option value="'+index+'" '+(p===index?'selected':'')+'>'+esc(n)+'</option>':'').join('')+'</select></label>':
        '<div class="lapOwner"><b>'+esc(db.projects[p])+'</b>'+(!removing?'<button id="delete" type="button" class="flat danger">Delete lap</button>':'')+'</div>'
    const fields=removing?'<div class="info">Remove this entire lap and recalculate project totals?<br><b>'+esc(intervalText(originalInterval(lap.s,lap.e)))+'</b></div>':
        clockFields('Start','from',lap?.s)+clockFields('End','to',lap?.e)+
        '<div id="lapPreview" class="lapPreview" aria-live="polite"></div>'
    const rate=kind==='edit'&&booked?'<div class="lapRate"><label>Hourly pay (USD)<input id="dayRate" type="number" required min="0" max="99999.99" step="0.01" value="'+decimal(booked.rate)+'"></label>'+
        '<small>Applies to all laps for this project on '+human(date)+'.</small></div>':''
    const reason='<label class="whyLabel" for="why">Explanation (required) <small id="whyCount"></small></label>'+
        '<textarea id="why" spellcheck="false" required placeholder="Explain why you need to '+(adding?'add':removing?'delete':'change')+' this lap."></textarea>'+
        '<small class="changeHint">Lapdesk will record the current date, time and explanation in Notes → Lap change log.</small>'
    dialog(title,project+fields+rate+reason,adding?'Add lap':removing?'Delete lap':'Save correction',()=>{
        const current=Date.now()
        const projectId=adding?Number($('manualProject').value):p
        const from=removing?null:readClock('fromDate','from',lap?.s)
        const to=removing?null:readClock('toDate','to',lap?.e)
        const explanation=$('why').value
        commit(()=>{
            const rate=$('dayRate')?rateCents($('dayRate').value):null
            manualLap(db,{kind,p:projectId,i,from,to,explanation,rateDay:date,rate},current)
            if(!removing)day=new Date(from)
        },(adding?'Lap added.':removing?'Lap deleted.':'Lap updated.')+' Explanation saved in the lap change log.')
    })
    $('modal').classList.add('lapDialog')
    if(removing){
        $('confirm').className='confirmDelete'
        $('cancel').onclick=()=>lapForm('edit',i,$('why').value,draft)
    }
    $('why').value=previousReason
    function update(){
        $('formError').textContent=''
        const count=wordsIn($('why').value)
        $('whyCount').textContent=count+' / 300 words'
        $('whyCount').classList.toggle('danger',count>300)
        $('confirm').disabled=count>300||count===0
        if(count>300)message('Shorten your explanation to 300 words or fewer.')
        if(removing)return
        const from=readClock('fromDate','from',lap?.s),to=readClock('toDate','to',lap?.e)
        const complete=['fromDate','from','toDate','to'].every(id=>$(id).value)
        const issue=intervalIssue(db,i,from,to,Date.now())
        const area=$('lapPreview')
        area.classList.toggle('issue',!!(complete&&issue))
        if(!complete)area.textContent='Enter the start and end times to see the duration.'
        else if(issue)area.textContent=issue
        else{
            const selectedProf=adding?db.profiles[+$('manualProject').value]:prof
            area.textContent='Duration · '+exact(to-from)+(localDate(from)!==localDate(to-1)?'  ·  Split by date at midnight':'')+
                (selectedProf.rate==null?'  ·  Hourly pay needed':'')
        }
    }
    if(kind==='edit'&&draft){
        for(const [id,value] of Object.entries(draft))if($(id))$(id).value=value
    }
    if(!removing){
        let previousDate=$('fromDate').value
        $('fromDate').onchange=()=>{
            if($('toDate').value===previousDate)$('toDate').value=$('fromDate').value
            previousDate=$('fromDate').value
            update()
        }
    }
    if(kind==='edit')$('delete').onclick=()=>{
        const draft=Object.fromEntries(Array.from($('form').querySelectorAll('input'),field=>[field.id,field.value]))
        lapForm('delete',i,$('why').value,draft)
    }
    for(const field of $('form').querySelectorAll('input,select,textarea'))field.addEventListener('input',update)
    update()
    if(removing)$('why').focus()
}
$('addLap').onclick=()=>lapForm('add')
$('report').onclick=e=>{if(e.target.hasAttribute('data-edit'))lapForm('edit',+e.target.dataset.edit)}
function logEntryText(project,entry){
    const minutes=n=>Math.floor(n/60)+'h '+n%60+'m ('+n+' min)'
    const lines=[
        'Project · '+project,
        entry.reason+' · '+fmtWhen(entry.when),
        'Starting date · '+human(entry.date),
        'Hourly pay · '+money(entry.rate),
        '',
        'Project totals at this save',
        'Time · '+minutes(entry.minutes),
        'Total earnings · '+money(entry.gross),
        'Tax (35%) · '+money(entry.tax),
        'Other (25%) · '+money(entry.other),
        'Deposit to withholdings · '+money(entry.deposit),
        '',
        'Change in earnings · '+money(entry.change),
        'Change in deposit · '+money(entry.depositChange)
    ]
    if(entry.days.length){
        lines.push('','Work dates updated')
        for(const d of entry.days)lines.push([human(d.date),minutes(d.minutes),money(d.rate)+'/hr',money(d.gross)].join(' · '))
    }
    return lines.join('\r\n')
}
const copyIcon='<svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true"><rect x="7" y="7" width="10" height="11" rx="2"/><path d="M4.5 13H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h7a2 2 0 0 1 2 2v.5"/></svg>'
const doneIcon='<svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m3 10 4 4L17 4"/></svg>'
async function writeEntry(text,button){
    // WebView2 documents created from an HTML string can lack the async
    // clipboard API. Keep the fallback selection inside the active dialog.
    try{
        if(navigator.clipboard?.writeText){
            await navigator.clipboard.writeText(text)
            return true
        }
    }catch{}
    if(!button.isConnected||!$('modal').open)return false
    const box=document.createElement('textarea')
    box.readOnly=true
    box.value=text
    box.setAttribute('aria-label','Text for this log entry')
    box.className='copyBuffer'
    button.closest('.logCard').append(box)
    box.focus({preventScroll:true})
    box.select()
    let copied=false
    try{copied=document.execCommand('copy')}catch{}
    if(copied){
        box.remove()
        button.focus({preventScroll:true})
    }else{
        box.className='manualCopy'
        box.scrollIntoView({block:'nearest'})
        message('Automatic copy was unavailable. Press Ctrl+C to copy the selected entry.')
    }
    return copied
}
function enableLogCopy(project,entries){
    const list=document.querySelector('.logs')
    let previous,reset,writing=false
    list.onclick=async event=>{
        const button=event.target.closest('.copyEntry')
        if(!button||writing)return
        writing=true
        clearTimeout(reset)
        if(previous){previous.innerHTML=copyIcon+'Copy entry';previous.classList.remove('copied')}
        $('formError').textContent=''
        list.querySelector('.manualCopy')?.remove()
        try{
            const text=logEntryText(project,entries[Number(button.dataset.entry)])
            if(!await writeEntry(text,button)||!button.isConnected)return
            button.innerHTML=doneIcon+'Copied'
            button.classList.add('copied')
            previous=button
            reset=setTimeout(()=>{
                button.innerHTML=copyIcon+'Copy entry'
                button.classList.remove('copied')
            },2200)
        }finally{writing=false}
    }
}
const saveCount=n=>n+(n===1?' empty save':' empty saves')
function reviewEmptySaves(p,back){
    if(busy||db.open!=null)return
    const rows=emptySaveRows(db,p).reverse()
    if(!rows.length)return showLog(p,back)
    const choices=rows.map(({index,entry})=>({index,value:JSON.stringify(entry)}))
    const body='<p class="hint">These saves changed no work dates and added 0 minutes and $0.00. Your laps, notes, corrections and project totals will stay intact.</p>'+
        '<div class="choiceBar"><label><input type="checkbox" id="allEmpty">Select all</label><span id="emptyCount" role="status"></span></div>'+
        '<div id="emptyList">'+rows.map(({entry:e})=>
            '<label class="emptyRow"><input type="checkbox" class="emptyPick"><span>'+fmtWhen(e.when)+'</span>'+
            '<small>Totals at save &nbsp; '+e.minutes+' min &nbsp;·&nbsp; '+money(e.gross)+'</small></label>').join('')+'</div>'+
        '<div class="info">Lapdesk will make a full backup before deleting. Find it in <b>Backups</b> under <b>Before log cleanup</b>.</div>'
    dialog('Clean up empty saves · '+db.projects[p],body,'Delete selected',async()=>{
        const chosen=choices.filter((_,i)=>boxes[i].checked)
        if(!chosen.length||!window.confirm('Delete '+saveCount(chosen.length)+' from the project log for “'+db.projects[p]+'”? Lapdesk will back up all projects first.'))return
        if(await commit(()=>deleteEmptySaves(db,p,chosen))){
            showLog(p,back,'Deleted '+saveCount(chosen.length)+'. A recovery copy is available in Backups.')
        }
    },true)
    const all=$('allEmpty'),boxes=[...document.querySelectorAll('.emptyPick')]
    const update=()=>{
        const count=boxes.filter(box=>box.checked).length
        all.checked=count===boxes.length
        all.indeterminate=count>0&&!all.checked
        $('emptyCount').textContent=count+' of '+boxes.length+' selected'
        $('confirm').disabled=!count
    }
    all.onchange=()=>{for(const box of boxes)box.checked=all.checked;update()}
    $('emptyList').onchange=update
    $('confirm').className='confirmDelete'
    $('cancel').onclick=()=>{if(!busy)showLog(p,back)}
    update()
}
function showLog(p=db.selected,back=null,notice=''){
    const entries=db.log.filter(e=>e.p===p).reverse()
    const n=emptySaveRows(db,p).length
    let html=notice?'<p class="info" role="status">'+esc(notice)+'</p>':''
    if(n)html+='<div class="cleanupBar"><div><b>'+saveCount(n)+'</b><small>'+
        (db.open!=null?'Stop and save the open project to review these.':'Review old entries with no change in time or earnings.')+
        '</small></div><button type="button" id="cleanLog" '+(db.open!=null?'disabled':'')+'>Clean up empty saves</button></div>'
    html+='<div class="logs">'
    if(!entries.length)html+='<p class="info">Entries appear here when a work date’s reportable minutes or earnings change. You can review exact lap times on the calendar.</p>'
    for(const [index,e] of entries.entries()){
        html+='<article class="logCard"><div class="line"><div class="pair logWhen"><b>'+esc(e.reason)+'</b><small>'+fmtWhen(e.when)+'</small></div>'+
            '<button type="button" class="copyEntry" data-entry="'+index+'" aria-live="polite" title="Copy this log entry to the clipboard">'+copyIcon+'Copy entry</button></div>'+
            '<div class="detailsRow"><span>Started '+human(e.date)+'</span><span>'+money(e.rate)+'/hr</span><span>'+amount(e.minutes)+'</span></div>'+
            '<div class="detailsRow"><b>Total earnings '+money(e.gross)+'</b><span>Change '+money(e.change)+'</span></div>'+
            '<div class="detailsRow"><span>Tax (35%) '+money(e.tax)+'</span><span>Other (25%) '+money(e.other)+'</span><b>Deposit '+money(e.deposit)+'</b></div>'
        html+='<small>Change in deposit at this save &nbsp; '+money(e.depositChange)+'</small>'
        if(e.days.length){
            html+='<details><summary>Work dates updated</summary>'
            for(const d of e.days)html+='<div class="detailsRow"><span>'+human(d.date)+'</span><span>'+amount(d.minutes)+'</span><span>'+money(d.rate)+'/hr</span><b>'+money(d.gross)+'</b></div>'
            html+='</details>'
        }
        html+='</article>'
    }
    html+='</div><small>Each entry shows the cumulative project totals at that save. Use the latest deposit amount as the total to set aside.</small>'
    dialog('Project log · '+db.projects[p],html,null,null,true)
    enableLogCopy(db.projects[p],entries)
    if(n)$('cleanLog').onclick=()=>reviewEmptySaves(p,back)
    if(back){$('cancel').textContent='Back to projects';$('cancel').onclick=back}
}
$('log').onclick=()=>showLog()
$('export').onclick=()=>{
    if(!db.log.length&&!db.laps.some(l=>!l.draft&&l.e!=null))return message('Save a lap to export your records.')
    dialog('Export CSV','<label>Report<select id="which"><option value="Laps">Laps and daily earnings</option><option value="Project-log">Project log and withholdings</option></select></label><p class="hint">Exports saved entries across active and archived projects. Your current open entry is excluded. The project log records changes to daily reportable minutes or earnings.</p>','Export CSV',async()=>{
        const type=$('which').value
        if(type==='Project-log'&&!db.log.length)return message('No changes to daily minutes or earnings yet. Choose Laps and daily earnings to export exact times.')
        try{
            await exportFile(session,type,type==='Laps'?lapsCSV(db):logCSV(db))
            $('modal').close();message('Report saved. Check File Explorer for the CSV.')
        }catch(e){message('CSV export failed. '+e)}
    })
}

function backupTime(filename){
    const m=/^(?:Lapdesk|Before-delete|Before-cleanup)-(\d{4})(\d\d)(\d\d)T(\d\d)(\d\d)(\d\d)\.(\d{3})Z\.json$/.exec(filename)
    if(!m)throw Error('Unrecognized backup.')
    return Date.UTC(+m[1],+m[2]-1,+m[3],+m[4],+m[5],+m[6],+m[7])
}
function validateBackup(candidate){
    Plan.requireValid(candidate.plan)
    const amount=n=>Number.isSafeInteger(n)&&n>=0
    if(!Array.isArray(candidate.profiles)||candidate.profiles.length!==candidate.projects.length||
       !Array.isArray(candidate.log)||!candidate.log.every(row=>row&&Number.isInteger(row.p)&&candidate.projects[row.p]&&Array.isArray(row.days)))
        throw Error('Invalid project list or financial history.')
    for(const profile of candidate.profiles){
        const book=profile.book
        if(typeof book!=='object'||Array.isArray(book)||!Object.entries(book).every(([date,d])=>
            Plan.validDate(date)&&d&&amount(d.gross)&&amount(d.minutes)&&amount(d.rate)&&d.rate<=9999999))
            throw Error('Invalid daily earnings. Choose another backup.')
        sumBook(book)
    }
}
async function pollBackup(){
    try{latestBackup=await backupStatus(session)}
    catch(e){latestBackup={issue:String(e)}}
    const issue=!!latestBackup.issue
    $('backups').classList.toggle('danger',issue)
    $('backupLabel').textContent=issue?'Backup issue':'Backups'
    $('backups').title=issue?latestBackup.issue:'Last local backup · '+fmtWhen(latestBackup.timestamp)
    updateFoot()
}
function updateFoot(){
    const status=latestBackup?.issue?'Backup issue. Select Backups for details.':latestBackup?.timestamp?'Last local backup at '+time(latestBackup.timestamp)+'.':'Checking local backups…'
    $('foot').textContent='Lapdesk 3.0.3   •   '+status+'   •   Backups run every minute while Lapdesk is open. Amounts shown in USD.'
}
$('backups').onclick=async()=>{
    if(busy||editor||$('modal').open)return
    await pollBackup()
    let files=[],error=latestBackup?.issue
    try{files=await listBackups(session)}catch(e){error=String(e)}
    if(busy||editor||$('modal').open)return
    const disabled=!files.length||db.open!=null
    const issue=error?'<p class="error">'+esc(error)+'</p>':''
    const info='<p class="hint">Lapdesk backs up at launch and every minute while open. After each new backup, it removes the oldest automatic copies to stay within 1,440 copies or 256 MiB, whichever comes first. The newest copy is always kept.</p><p class="hint">Backups made before project deletion, log cleanup or a restore never expire automatically.</p>'
    const folder='<button id="folder" class="flat" type="button">Open backups folder</button>'
    const status=latestBackup?.timestamp?'<div class="info">Last backup · '+fmtWhen(latestBackup.timestamp)+'</div>':''
    const controls=disabled?'<p class="hint">'+(db.open!=null?'Stop and save your project before restoring a backup.':'No backups available.')+'</p>':
        '<label>Choose a backup to restore<select id="copy">'+files.map(name=>'<option value="'+esc(name)+'">'+(name.startsWith('Before-delete-')?'Before deletion · ':name.startsWith('Before-cleanup-')?'Before log cleanup · ':'')+fmtWhen(backupTime(name))+'</option>').join('')+'</select></label><small>Restoring replaces all projects, history and monthly goals with the chosen snapshot. A separate copy of the current data is kept. A running lap in that snapshot will be stopped at the backup time.</small>'
    dialog('Local backups',info+status+issue+folder+controls,disabled?null:'Restore backup',async()=>{
        const picker=$('copy'),filename=picker.value,t=backupTime(filename)
        const stillOpen=()=>$('modal').open&&$('copy')===picker&&picker.value===filename
        if(picker.disabled||!stillOpen())return
        picker.disabled=$('confirm').disabled=true
        try{
            const raw=await loadBackup(session,filename)
            if(!stillOpen()||busy||editor||db.open!=null)return
            const candidate=normalise(raw,t)
            validateBackup(candidate)
            const live=running(candidate)
            if(live)live.e=Math.max(live.s+1,t)
            expireTasks(candidate,Date.now())
            if(!confirm('Restore '+candidate.projects.length+' project(s) and '+candidate.laps.length+' lap(s) from '+fmtWhen(t)+'? Your current records will be backed up first.'))return
            await commit(()=>{db=candidate;day=new Date(t);resumed=false},'Backup restored.',true)
        }catch(e){if(stillOpen())message('Cannot restore backup. '+e)}
        finally{if(stillOpen())picker.disabled=$('confirm').disabled=false}
    })
    $('folder').onclick=async()=>{try{await showBackups(session)}catch(e){message(String(e))}}
}
function cal(now){
 const y=day.getFullYear(),m=day.getMonth(),first=new Date(y,m,1)
 $('month').textContent=day.toLocaleString('en-US',{month:'long',year:'numeric'})
 let html='Su Mo Tu We Th Fr Sa'.split(' ').map(d=>'<small>'+d+'</small>').join('')+'<i></i>'.repeat(first.getDay())
 const marked=new Set()
 const due=PlanUI.dueDays(key(first).slice(0,7))
 for(let l of db.laps){
 let a=Math.max(+first,l.s),b=Math.min(+new Date(y,m+1,1),l.e??now)
 while(a<b){marked.add(new Date(a).getDate());a=start(new Date(a),1)}
 }
 for(let i=1;i<=new Date(y,m+1,0).getDate();i++){
 let d=new Date(y,m,i)
 html+='<button data-day="'+i+'" '+(due.has(i)?'title="Goal due · Open Make Ends Meet for details" ':'')+'class="'+(due.has(i)?'dueDay ':'')+(marked.has(i)?'worked ':'')+(key(d)===key(new Date(now))?'today ':'')+(i===day.getDate()?'selected':'')+'">'+i+'</button>'
 }
 $('days').innerHTML=html
}
$('days').onclick=e=>{if(e.target.dataset.day){day.setDate(+e.target.dataset.day);draw()}}
function shift(n){day=new Date(day.getFullYear(),day.getMonth()+n,1);draw()}
$('prev').onclick=()=>shift(-1);$('next').onclick=()=>shift(1);$('today').onclick=()=>{day=new Date(Date.now());draw()}
function report(now){
    const rows=parts(db,day,now),groups=group(rows),date=key(day),rules=new Set()
    let sum=0,html=''
    $('date').textContent=day.toLocaleDateString('en-US',{weekday:'short',month:'short',day:'numeric',year:'numeric'})
    $('count').textContent=rows.length+' lap'+(rows.length===1?'':'s')
    for(const [p,ls] of groups){
        const prof=db.profiles[p],stored=prof.book[date],ms=total(ls),rule=stored?.rule??db.rule
        const rate=stored?.rate??prof.rate,n=roundMinutes(ms,rule)
        const pending=ls.some(l=>l.draft)
        const pay=rate==null?'Hourly pay needed':money(daily(ms,rate,rule).gross)+(pending?' preview':' earned')
        sum+=n;rules.add(rule)
        html+='<div class="line tot"><div class="reportName"><b>'+esc(db.projects[p])+'</b>'+(prof.archived?' <small>· Archived</small>':taskComplete(prof,now)?' <small>· Complete</small>':'')+'<br><small class="dayPay">'+pay+'</small></div><div class="right"><b>'+amount(n)+'</b><br><small>Exact '+exact(ms)+'</small></div></div>'
        for(const l of ls){
            const live=l.e==null&&l.y===now&&now<start(day,1)
            const action=live?'<small>Live</small>':db.open!=null?'<small>'+(l.draft?'Open':'Saved')+'</small>':'<button class="flat" data-edit="'+l.i+'">Edit</button>'
            const badge=l.manual?'Manual':l.edited?'Edited':l.deadlineStop?'Deadline':l.idleStop?'Auto-stop':''
            const [a,b]=lapOffsets(l.x,l.y)
            const end=live?'Now':l.y===start(day,1)?'24:00:00':time(l.y)
            const interval=a?time(l.x)+' UTC'+a+'<br>'+end+' UTC'+b:time(l.x)+' – '+end
            html+='<div class="row"><small>'+interval+(badge?'<span class="origin">'+badge+'</span>':'')+'</small><b>'+duration(l.y-l.x)+'</b>'+action+'</div>'
        }
    }
    if(rows.length)html='<div class="summary"><div class="amount">'+amount(sum)+'</div><small>Sum of project minutes &nbsp; · &nbsp; Exact '+exact(total(rows))+'</small></div>'+html
    else html='<div class="empty"><h2>'+(db.projects.length?'No laps on this day':'Ready for your first lap?')+'</h2>'+(db.projects.length?'Select a marked date to review your time.':'Add a project and its hourly pay to start.')+'</div>'
    if($('report').dataset.content!==html){$('report').innerHTML=html;$('report').dataset.content=html}
    $('note').textContent=rows.length?'Rounded once per project per day. '+(rules.size===1?ruleName([...rules][0])+'.':'Using each saved rule.')+(now<start(day,1)&&rows.some(l=>l.e==null)?' Includes running time.':''):''
}
function finance(now){
    const prof=selected()
    if(!prof)return
    const preview=db.open!=null,unpriced=prof.rate==null
    let summary=null
    if(!unpriced)summary=sumBook(preview?calculate(db,db.selected,now):prof.book)
    $('bookStatus').textContent=unpriced?'Pay needed':preview?'Preview':'Saved'
    $('bookStatus').className='badge'+(preview?' open':'')
    $('started').textContent=human(prof.date)
    $('hourly').textContent=money(prof.rate)
    for(const name of ['gross','deposit','tax','other'])$(name).textContent=money(summary?.[name])
    const todayRate=prof.book[localDate(now)]?.rate
    let hint=''
    if(unpriced)hint=preview?'Press Save project after stopping to enter pay for this project.':'Set hourly pay to include your existing laps in earnings.'
    else if(todayRate!=null&&todayRate!==prof.rate)hint='Today’s saved rate is '+money(todayRate)+'/hr. The new hourly pay applies on new work dates.'
    $('rateHint').textContent=hint
    $('rateHint').hidden=!hint
}
function completionText(profile){
    return (profile.completion==='manual'?'Completed · ':'Deadline reached · ')+fmtWhen(profile.completedAt??profile.task.dueAt)
}
function displayTask(now){
    const prof=selected(),strip=$('taskStrip')
    const finished=taskComplete(prof,now)
    const left=prof?.task?.dueAt-now
    strip.hidden=!finished&&!(left>0&&left<360*minuteMS)
    if(strip.hidden)return
    strip.classList.toggle('finished',finished)
    strip.classList.toggle('urgent',!finished&&left<=15*minuteMS)
    $('taskCaption').textContent=finished?'✓ Complete':'Task time left'
    $('timeLeft').textContent=finished?'':duration(Math.ceil(left/1000)*1000)
    $('taskDue').textContent=finished?completionText(prof):'Due '+fmtWhen(prof.task.dueAt)
}
function warningLabel(m){
    return m===0?'Task complete':m===1440?'1-day reminder':m>=60?m/60+'-hour reminder':m+'-minute reminder'
}
function snoozeLabel(ms){
    if(ms<=0)return ''
    return 'Snooze '+(ms>=minuteMS?ms/minuteMS+' min':ms/1000+' sec')
}
// Deadline acknowledgements share the notes write queue. They never submit,
// discard or close the current editor, and never post financial history.
let taskWriting=false,taskRetry=0,taskProblem='',noticeSeq=0,activeNotices=[],lastPlan='',lastCards=''
async function updateTasks(fn){
    if(taskWriting||busy)return
    taskWriting=true
    const apply=async e=>{
        busy=true
        if(e)e.writing=true
        try{
            const next=JSON.parse(JSON.stringify(db))
            fn(next)
            await writeState(next)
            if(running(db)&&next.laps.at(-1)?.deadlineStop)day=new Date(next.laps.at(-1).e-1)
            db=next
            taskRetry=0
            taskProblem=''
            if($('roster'))$('roster').refresh?.()
        }catch(err){
            taskProblem='Could not save the task update. '+(err.message||String(err))
            revealSaveFailure()
            taskRetry=Date.now()+4000
            lastPlan=''
            if(editor)editor.problem=taskProblem
            else message(taskProblem)
        }finally{busy=false}
    }
    try{
        if(editor)await queueNotes(apply)
        else await apply()
    }finally{
        taskWriting=false
        draw()
    }
}
function replyToTask(id,snooze){
    const n=activeNotices.find(n=>n.id===id)
    if(!n)return
    if(taskWriting||busy){
        setTimeout(()=>replyToTask(id,snooze),150)
        return
    }
    const now=Date.now()
    const current=taskPlan(db,now).notices.find(r=>r.p===n.p)
    if(!current||current.dueAt!==n.dueAt||current.threshold!==n.threshold||db.projects[n.p]!==n.name)return wakeTasks()
    if(snooze&&!n.delay)return wakeTasks()
    return updateTasks(next=>answerTask(next,n,snooze?n.delay:0,now))
}
$('taskAlerts').onclick=event=>{
    const btn=event.target.closest('button[data-notice]')
    if(btn)replyToTask(+btn.dataset.notice,btn.dataset.snooze==='yes')
}
function presentTasks(now,plan){
    const box=$('taskAlerts')
    const cards=plan.notices.map(n=>{
        const name=db.projects[n.p]
        const old=activeNotices.find(a=>a.name===name&&a.p===n.p&&a.threshold===n.threshold&&a.dueAt===n.dueAt&&a.acceptedAt===n.acceptedAt)
        const delay=snoozeLength(n,now)
        const body=n.threshold===0?(db.open===n.p?'Review your time and choose Save project.':'The task deadline has passed.'):
            (n.dueAt-now<360*minuteMS?'Due '+fmtWhen(n.dueAt):'Your task duration timer is running.')
        return {...n,name,delay,id:old?.id??++noticeSeq,title:warningLabel(n.threshold),body}
    })
    activeNotices=cards
    const head=cards[0]
    const native={next:plan.next,id:head?.id??0,title:head?.title??'',project:head?head.name+(cards.length>1?'  (+'+(cards.length-1)+' more)':''):'',snooze:head?snoozeLabel(head.delay):''}
    const token=JSON.stringify(native)
    if(lastPlan!==token){
        const previous=lastPlan
        lastPlan=token
        if(typeof planReminder==='function'&&(previous||head||plan.next)){
            planReminder(session,native).catch(()=>{
                if(lastPlan===token)lastPlan=''
                message('Windows reminder unavailable. Keep Lapdesk visible for reminders.')
            })
        }
    }
    const key=JSON.stringify(cards)+taskProblem
    if(key!==lastCards){
        lastCards=key
        box.innerHTML=cards.map(n=>'<article class="alarmCard'+(!n.threshold?' ended':'')+'">'+
            '<div class="alarmTitle"><span class="alarmDot"></span>'+n.title+'</div><b>'+esc(n.name)+'</b><small>'+esc(n.body)+'</small>'+
            (taskProblem?'<small class="danger">'+esc(taskProblem)+'</small>':'')+
            '<div class="alarmActions">'+(n.delay?'<button type="button" data-notice="'+n.id+'" data-snooze="yes">'+snoozeLabel(n.delay)+'</button>':'')+
            '<button type="button" data-notice="'+n.id+'">Dismiss</button></div></article>').join('')
    }
    if(!head){
        if(!box.hidden&&box.hidePopover&&box.matches(':popover-open'))box.hidePopover()
        box.hidden=true
        return
    }
    const host=$('noteWindow').open?$('noteWindow'):$('modal').open?$('modal'):document.body
    if(box.parentNode!==host)host.append(box)
    box.hidden=false
    if(box.showPopover&&!box.matches(':popover-open'))box.showPopover()
}
function wakeTasks(){
    if(!db||busy||taskWriting)return
    const now=Date.now()
    displayTask(now)
    presentResume(now)
    if(now>=taskRetry&&db.profiles.some(prof=>prof.task&&!prof.completedAt&&prof.task.dueAt<=now)){
        return updateTasks(next=>expireTasks(next,now))
    }
    presentTasks(now,taskPlan(db,now))
}

function tick(force=false){
    wakeTasks()
    noteClock()
    const live=running(db),wall=Date.now(),date=localDate(wall)
    const now=live?Math.min(wall,selected()?.task?.dueAt??wall):wall
    if($('modal').open&&$('restDeadlines'))PlanUI.tickDeadlines(wall)
    if(last!==date){if(last===key(day))day=new Date(now);last=date;force=true}
    if(force||live&&!document.querySelector('#days .today.worked')&&date.slice(0,7)===key(day).slice(0,7))cal(now)
    if(!force&&!live)return
    const ended=db.laps.at(-1)
    const stopped=ended?.draft&&ended.p===db.open&&ended.e!=null?ended:null
    $('clock').textContent=duration(live?Math.max(0,now-live.s):stopped?stopped.e-stopped.s:0)
    if(db.open!=null){
        const laps=db.laps.filter(l=>l.draft)
        const t=laps.reduce((ms,l)=>ms+Math.max(0,(l.e??now)-l.s),0)
        const auto=live&&db.idleMinutes?'Auto-stop after '+db.idleMinutes+' min without input. ':''
        $('entryHint').innerHTML='<b>'+laps.length+(laps.length===1?' lap':' laps')+' in this entry · '+duration(t)+'</b><span>'+auto+(live?'Stop and save to switch or exit.':'Save this entry before switching projects or closing Lapdesk.')+'</span>'
    }else{
        $('entryHint').textContent=db.selected!=null?(taskComplete(selected())?'To reopen this project, choose Edit details and change Status to Active.':'Open a project to start a new entry. Saved laps stay on your calendar.'):db.projects.length?'Restore an archived project or add a new one.':'Add a project to begin. Only one project can be open at a time.'
    }
    report(now)
    if(force||Math.floor(now/1000)!==latestTick){
        finance(now)
        PlanUI.update(now,force)
        latestTick=Math.floor(now/1000)
    }
}
function draw(){
    markNotes()
    if(!running(db))resumed=false
    showIdleStatus()
    const open=db.open!=null,live=running(db),has=db.selected!=null
    const done=has&&taskComplete(selected())
    const options=complete=>db.projects.map((n,i)=>selectable(db,i)&&taskComplete(db.profiles[i])===complete?'<option value="'+i+'">'+(complete?'✓ ':'')+esc(n)+'</option>':'').join('')
    const finished=options(true)
    $('project').innerHTML=(options(false)+(finished?'<optgroup label="Complete">'+finished+'</optgroup>':''))||'<option value="">'+(db.projects.length?'All projects archived':'Choose a project')+'</option>'
    $('project').disabled=!has||open
    $('project').value=db.selected??''
    $('project').title=has?db.projects[db.selected]:''
    $('projectLabel').textContent=open?'Project open':'Project'
    $('new').hidden=open
    const lastLap=open&&db.laps.at(-1)?.draft
    $('status').textContent=live?'Running':lastLap?(autoStoppedLap()&&!done?'Auto-stopped':'Last lap'):done?'Complete':open?'Ready for a lap':'Current lap'
    $('toggle').className=live?'mint stop':open?'mint resume':'mint'
    $('toggle').disabled=!!(done&&open&&!live)
    $('toggle').textContent=live?'Stop':done?(open?'Complete':'Edit project'):open?'Start lap':has?'Open project':db.projects.length?'View archived':'Get started'
    $('save').hidden=!open
    $('save').disabled=!!live
    $('addLap').disabled=open||!has||done
    $('addLap').title=open?'Stop and save your project first.':done?'Reopen this project to add new laps.':has?'Record a lap for a past time':'Select an active project first.'
    $('finance').hidden=!has
    $('finishProject').hidden=open||!has||done
    $('details').hidden=open
    $('details').textContent=selected()?.rate==null?'Set hourly pay':'Edit details'
    $('manage').disabled=open||!db.projects.length
    $('manage').title=open?'Save the open project first.':'Edit, complete, archive, restore or delete projects.'
    $('settings').disabled=open
    $('export').disabled=open
    $('warning').hidden=!db.review&&!resumed
    if(resumed)$('warning').textContent='A timer was running when Lapdesk last closed. Check the elapsed time. After stopping and saving, you can correct the lap with Edit.'
    if(db.review)$('warning').innerHTML='Multiple old timers were running, so they were stopped during upgrade. Review the overlapping laps before reporting. <button class="flat" id="reviewDone">Dismiss</button>'
    if(db.review)$('reviewDone').onclick=()=>commit(()=>{delete db.review})
    tick(true)
    updateFoot()
}
async function init(){
    await setNotesOpen(session,false)
    const raw=await readState(session)
    db=normalise(raw,Date.now())
    PlanUI.init()
    resumed=!!running(db)
    if(db.laps.at(-1)?.draft&&db.laps.at(-1).deadlineStop)day=new Date(db.laps.at(-1).e-1)
    if(JSON.stringify(db)!==raw)await writeState(db)
    draw()
    pollBackup()
    setInterval(()=>{if(!busy)tick()},500)
    setInterval(pollBackup,10000)
    setInterval(syncIdle,1000)
    window.addEventListener('focus',()=>{syncIdle();wakeTasks()})
    document.addEventListener('visibilitychange',()=>{if(!document.hidden){syncIdle();wakeTasks()}})
    syncIdle()
}
init().catch(e=>{alert('Cannot load timer data. '+e)})
