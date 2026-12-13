'use strict'
const PlanUI=(()=>{
    const {monthOf,atNoon,monthOffset,days,daysIn,isPlanned,active,balances,allocate,estimateRate,outlook}=Plan
    let month,focusDate,previousDay,calendar=false,visible=false,accounts,view,dragging=null,lastLiveKey=''
    const today=()=>localDate(Date.now())
    const current=()=>monthOf(today())
    const prefs=()=>db.plan?.preferences||Plan.empty().preferences
    const monthName=m=>atNoon(m+'-01').toLocaleString('en-US',{month:'long',year:'numeric'})
    const brief=d=>atNoon(d).toLocaleString('en-US',{month:'short',day:'numeric'})
    const span=n=>n==null?'—':Math.floor(n/60)+'h '+n%60+'m'
    const countDays=n=>n+' day'+(n===1?'':'s')
    const pct=(n,total)=>total?n>=total?100:Math.min(99,Math.round(n*100/total)):0
    const bar=(n,total)=>'<progress class="fundBar" aria-label="Funding progress" value="'+n+'" max="'+(total||1)+'"></progress>'
    const shapes={
        plan:'<path d="M5 6h2m4 0h9M5 12h2m4 0h9M5 18h2m4 0h9"/>',
        calendar:'<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 10h18m-13 5h2m4 0h2"/>',
        settings:'<path d="M3 7h5m4 0h9M3 17h9m4 0h5"/><circle cx="10" cy="7" r="2.3"/><circle cx="14" cy="17" r="2.3"/>',
        bill:'<path d="M6 3h12a1 1 0 0 1 1 1v17l-3.5-2-3.5 2-3.5-2L5 21V4a1 1 0 0 1 1-1ZM9 8h6m-6 4h4"/>',
        savings:'<path d="M13 3a9 9 0 1 0 8 9m-9-4a4 4 0 1 0 4 4M12 12l6-6V3l3-1v4l-3 1"/>',
        vacation:'<path d="M3 13a9 9 0 0 1 18 0c-2-2-4-2-6 0-2-2-4-2-6 0-2-2-4-2-6 0ZM12 4V2m0 10v9m-6 0h12M9 13c0-4 1-7 3-9 2 2 3 5 3 9"/>',
        rest:'<path d="M3 10h14v5a5 5 0 0 1-5 5H8a5 5 0 0 1-5-5zm14 1h1a3 3 0 0 1 0 6h-1M7 3v3m5-3v3"/>',
        edit:'<path d="M4 16 16 4a2.8 2.8 0 0 1 4 4L8 20l-5 1zm10-10 4 4"/>',
        grip:'<path stroke-width="3.1" d="M9 5h.01M15 5h.01M9 12h.01M15 12h.01M9 19h.01M15 19h.01"/>',
        trend:'<path d="M3 17 9 11l4 4 8-9m-6 0h6v6"/>',
        tick:'<path d="m5 12 5 5 9-10"/>',
        plus:'<path d="M5 12h14M12 5v14"/>',
        prev:'<path d="m15 6-6 6 6 6"/>',next:'<path d="m9 6 6 6-6 6"/>'
    }
    const icon=(name,size=17)=>'<svg aria-hidden="true" width="'+size+'" height="'+size+'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">'+shapes[name]+'</svg>'
    function updatePlan(fn,note=''){
        return commit(()=>{
            db.plan??=Plan.empty()
            fn(db.plan)
            Plan.requireValid(db.plan)
        },note)
    }
    function setMonth(m,date){
        if(!Plan.validMonth(m))return
        month=m
        focusDate=date||((m===current())?today():m+'-01')
    }
    function show(open){
        visible=open
        $('workView').hidden=open
        $('planView').hidden=!open
        $('workTab').setAttribute('aria-pressed',!open)
        $('planTab').setAttribute('aria-pressed',open)
        if(open&&!month)setMonth(current())
        if(open)draw()
        window.scrollTo(0,0)
    }
    function init(){
        $('workTab').onclick=()=>show(false)
        $('planTab').onclick=()=>show(true)
        $('miniBack').onclick=()=>show(false)
        $('miniStop').onclick=()=>{if(running(db))$('toggle').click()}
        $('goalStrip').onclick=()=>{calendar=false;setMonth(current());show(true)}
        $('importCopy').onclick=importCopy
        const pane=$('planContents')
        pane.onclick=handleClick
        pane.onchange=handleChange
        pane.ondragstart=e=>{
            const row=e.target.closest('[data-row]')
            if(!row)return
            dragging=+row.dataset.row
            e.dataTransfer.setData('text/plain',String(dragging))
            e.dataTransfer.effectAllowed='move'
            row.classList.add('lifting')
        }
        pane.ondragover=e=>{
            const row=e.target.closest('[data-row]')
            if(!row||dragging==null)return
            e.preventDefault()
            e.dataTransfer.dropEffect='move'
            for(const el of pane.querySelectorAll('.dropBefore,.dropAfter'))el.classList.remove('dropBefore','dropAfter')
            const index=id=>view.rows.findIndex(g=>g.id===id)
            if(+row.dataset.row!==dragging)row.classList.add(index(dragging)>index(+row.dataset.row)?'dropBefore':'dropAfter')
        }
        pane.ondrop=e=>{
            const row=e.target.closest('[data-row]')
            if(!row||dragging==null)return
            e.preventDefault()
            const target=view.rows.findIndex(g=>g.id===+row.dataset.row)
            reorder(dragging,target)
            dragging=null
        }
        pane.ondragend=()=>{
            dragging=null
            for(const el of pane.querySelectorAll('[data-row]'))el.classList.remove('lifting','dropBefore','dropAfter')
        }
    }
    function reorder(id,index){
        const ids=view.rows.map(g=>g.id),i=ids.indexOf(id)
        if(i<0||i===index||index<0||index>=ids.length)return
        ids.splice(i,1)
        ids.splice(index,0,id)
        updatePlan(p=>p.orders[month]=ids,'Priority order saved.').then(ok=>{
            if(ok)$('planContents').querySelector('[data-move="'+id+'"]')?.focus({preventScroll:true})
        })
    }
    async function importCopy(){
        if(busy||db.projects.length||db.laps.length||db.open!=null)return
        try{
            const candidate=normalise(await readOriginal(session),Date.now())
            if(candidate.open!=null||running(candidate))throw Error('Save the open project in 2.9 before copying.')
            if(!candidate.projects.length)throw Error('No saved projects in 2.9 yet.')
            if(!confirm('Copy '+candidate.projects.length+' project(s) and '+candidate.laps.length+' lap(s) into Lapdesk 3.0.2? This includes notes, logs, deadlines and timer settings. Your goals stay here. The two copies will not sync.'))return
            await commit(()=>{
                if(db.projects.length||db.laps.length||db.open!=null)throw Error('Lapdesk 3.0.2 already has projects.')
                if(db.plan)candidate.plan=db.plan
                if(db.hidePlanner)candidate.hidePlanner=true
                db=candidate
                day=new Date(Date.now())
                resumed=false
            },'Copied into Lapdesk 3.0.2. Your 2.9 data stays separate.',true)
        }catch(err){message('Could not copy your records. '+(err.message||String(err)))}
    }
    function dueDays(m){
        const dates=new Set()
        if(!db.hidePlanner&&db.plan?.preferences?.dueMarks){
            try{for(const row of active(db.plan,m))if(row.dueDate&&!row.paid)dates.add(+row.dueDate.slice(-2))}
            catch{dates.clear()}
        }
        return dates
    }
    function celebrate(raw){
        if(!db.plan?.preferences?.celebrate||(!db.plan.goals?.length&&!db.plan.vacations?.length))return
        const before=JSON.parse(raw),m=current()
        const previous=allocate(before.plan||Plan.empty(),m,balances(before))
        const next=allocate(db.plan,m,balances(db))
        if(next.available<=previous.available)return
        const won=next.rows.filter(a=>a.complete&&a.goal&&previous.rows.some(b=>b.id===a.id&&!b.complete&&b.goal===a.goal))
        if(!won.length)return
        const label=won.length===1?won[0].name:won.length+' goals'
        message('✓ Fully funded this month · '+label+(next.gap===0?' · All goals covered!':''))
    }
    function refreshStrip(now,reset){
        const strip=$('goalStrip'),m=current()
        if(!db.plan?.preferences?.live){
            strip.hidden=true
            return
        }
        // Reuse saved balances, and update only when daily earnings can change.
        const id=m+':'+(db.open==null?'closed':db.open+':'+Math.floor(now/1000))
        if(!reset&&id===lastLiveKey)return
        lastLiveKey=id
        const saved=allocate(db.plan,m,accounts)
        const pending=db.open!=null&&db.laps.some(l=>l.draft)
        const preview=pending?allocate(db.plan,m,balances(db,now)):saved
        const g=preview.rows.find(g=>!g.complete)
        strip.hidden=!preview.rows.length
        if(strip.hidden){strip.replaceChildren();return}
        const label=g?'Funding '+esc(g.name):'Monthly goals covered'
        const details=g?money(g.funded)+' of '+money(g.goal):money(preview.surplus)+' surplus'
        const delta=preview.net-saved.net
        const info=pending?'Entry preview this month · '+(delta>=0?'+':'')+money(delta):'Make Ends Meet'
        const html='<span>'+icon(g?.kind||'tick')+' '+label+'</span>'+bar(g?g.funded:1,g?g.goal:1)+
            '<b>'+details+'</b><span>'+info+' '+icon('next',15)+'</span>'
        if(strip.innerHTML!==html)strip.innerHTML=html
    }
    function update(now,force){
        $('importBanner').hidden=typeof readOriginal!=='function'||db.projects.length>0||db.laps.length>0
        const hide=!!db.hidePlanner
        if(previousDay!==today()){
            // An open editor must keep the month shown when it was opened.
            if(previousDay&&!$('modal').open&&month===monthOf(previousDay)&&focusDate===previousDay)setMonth(current())
            previousDay=today()
        }
        $('planTab').parentElement.hidden=hide
        if(hide&&visible)show(false)
        if(hide||!visible&&!db.plan?.preferences?.live){
            $('goalStrip').hidden=true
            return
        }
        if(visible)timerHeader()
        try{
            if(force||!accounts){
                Plan.requireValid(db.plan)
                accounts=balances(db)
            }
            refreshStrip(now,force)
            if(visible&&force)render()
        }catch{
            $('goalStrip').hidden=true
            if(visible)$('planContents').innerHTML='<section><h2>Monthly plan unavailable</h2><p class="hint">Your timer still works. Return to Timer to continue. Check your backups before restoring an earlier copy of all Lapdesk records.</p></section>'
        }
    }
    function timerHeader(){
        $('planTimer').hidden=db.open==null
        if(db.open!=null){
            $('miniProject').textContent=db.projects[db.open]
            $('miniClock').textContent=$('clock').textContent
            $('miniStop').hidden=!running(db)
            $('miniClock').hidden=!running(db)
            $('miniStatus').textContent=running(db)?'Running · Save to include this entry':taskComplete(selected())?'Complete · Save to include this entry':'Open · Only saved earnings are shown'
        }
    }
    function titleBar(){
        return '<div class="planHead"><div class="monthPicker"><button id="planPrev" aria-label="Previous plan month">'+icon('prev')+
            '</button><h2>'+monthName(month)+'</h2><button id="planNext" aria-label="Next plan month">'+icon('next')+
            '</button>'+(month===current()?'':'<button class="flat" id="planNow">Today</button>')+'</div>'+
            '<div class="planActions"><div class="viewNav" aria-label="Monthly view"><button id="asList" aria-pressed="'+!calendar+'">'+icon('plan')+
            ' Plan</button><button id="asCalendar" aria-pressed="'+calendar+'">'+icon('calendar')+' Calendar</button></div>'+
            '<button id="planOptions" title="Plan settings" aria-label="Plan settings">'+icon('settings')+'<span>Options</span></button>'+
            '<button id="tripStart">'+icon('vacation')+' Vacation</button><button class="addGreen" id="newGoal">'+icon('plus')+' Add goal</button></div></div>'
    }
    function overview(stats,rate){
        const {allocated,target,gap,surplus,available}=view
        const percent=pct(allocated,target)
        const past=month<current()
        const metric=(label,value,detail)=>'<div class="planMetric"><small>'+label+'</small><strong>'+value+'</strong><small>'+detail+'</small></div>'
        const scope=target?'of '+money(target)+' planned':'Add a bill or savings goal'
        const work=rate?stats.minutes.toLocaleString('en-US')+' total min':gap?'Choose a rate':'0 total min'
        const n=stats.remaining.length
        const daily=!n&&gap?'No days left':rate||!gap?span(stats.perDay):'—'
        const ring='<div class="goalRing" role="img" aria-label="'+percent+'% funded"><svg viewBox="0 0 80 80"><circle cx="40" cy="40" r="35"/>'+
            '<circle class="ringValue" cx="40" cy="40" r="35" pathLength="100" stroke-dasharray="'+percent+' 100"/></svg><b>'+percent+'%</b></div>'
        return '<div class="planSummary">'+
            '<div class="fundTotal">'+ring+'<div><small>Goals funded</small><strong>'+money(allocated)+'</strong><small>'+scope+'</small></div></div>'+
            metric(gap?'Still needed':'Surplus',money(gap||surplus),money(available)+' available')+
            (past?metric('Work logged',span(view.minutes),view.minutes+' total min')+metric('Goals covered',view.rows.filter(g=>g.complete).length+' of '+view.rows.length,'Saved history'):
            metric('Work remaining',span(stats.minutes),work)+metric('Per workday',daily,countDays(n)+' planned'))+
            '</div>'
    }
    function goalList(stats){
        const rows=view.rows
        let html='<section class="priorityCard"><div class="line"><h2>Funding order</h2><small>'+rows.filter(g=>g.complete).length+' of '+rows.length+' funded</small></div>'
        if(!rows.length)return html+'<div class="planEmpty">'+icon('savings',34)+'<h3>What would you like to cover?</h3><p>Start with rent, a utility bill or something you’re saving for. Money goes to the first goal until it’s full.</p><button id="emptyGoal">Add your first goal</button></div></section>'
        html+='<small>Drag goals or select the dotted handle to change which one gets funded first.</small>'
        for(const g of rows){
            const risk=stats.risks.find(a=>a.id===g.id)
            const savings=g.kind==='savings',name=esc(g.name)
            const details=[]
            if(g.dueDate)details.push('Due '+brief(g.dueDate))
            if(savings)details.push(money(g.saved+g.funded)+' of '+money(g.cents)+' saved')
            else if(!g.dueDate)details.push(g.repeat?'Monthly':'One time')
            const status=g.complete?'<span class="covered">'+icon('tick',13)+(savings&&!g.met?'Month funded':'Funded')+'</span>':
                risk?'<span class="paceRisk">'+risk.status+'</span>':''
            html+='<article class="goalRow'+(g.complete?' coveredRow':'')+'" data-row="'+g.id+'">'+
                '<button type="button" draggable="true" class="gripBtn" data-move="'+g.id+'" title="Drag or choose a priority" aria-label="Move '+name+'">'+icon('grip',19)+'</button>'+
                '<div class="goalSym '+g.kind+'">'+icon(g.kind,20)+'</div>'+
                '<div class="goalBody"><div class="goalLine"><button class="goalName" data-editgoal="'+g.id+'" title="Edit '+name+'">'+name+'</button>'+
                '<span class="amountPair"><b>'+money(g.funded)+'</b> / '+money(g.goal)+'</span></div>'+
                bar(g.goal?g.funded:1,g.goal||1)+'<div class="goalSub"><span>'+details.join(' · ')+'</span>'+status+'</div></div>'+
                (savings?'<span class="savedLabel">Savings</span>':'<label class="paidLabel"><input type="checkbox" data-paid="'+g.id+'" aria-label="Paid '+name+'" '+(g.paid?'checked':'')+'>Paid</label>')+
                '<button class="editGoal" title="Edit goal" aria-label="Edit '+name+'" data-editgoal="'+g.id+'">'+icon('edit',15)+'</button></article>'
        }
        return html+'<div class="planFoot"><small>Paid is a reminder for you. It keeps the bill in this month’s total.</small></div></section>'
    }
    function incomeCard(){
        const entry=(name,n,css='')=>'<div class="moneyLine '+css+'"><span>'+name+'</span><b>'+money(n)+'</b></div>'
        const incomes=(db.plan?.income||[]).filter(item=>monthOf(item.date)===month).sort((a,b)=>a.date.localeCompare(b.date))
        return '<section class="incomeCard"><div class="line"><h2>Monthly income</h2><button id="addOutside" class="flat">＋ Add income</button></div>'+
            entry('Saved earnings',view.gross)+entry('Tax · 35%',-view.tax||0)+entry('Other · 25%',-view.other||0)+
            entry('Take-home pay',view.net,'takeHome')+entry('Outside income',view.outside)+
            incomes.map(item=>'<button class="sourceItem" data-income="'+item.id+'"><span>'+brief(item.date)+' · '+esc(item.name)+'</span><b>'+money(item.cents)+' '+icon('edit',13)+'</b></button>').join('')+
            entry('Available',view.available,'incomeTotal')+'</section>'
    }
    function forecastCard(stats,rate){
        if(month<current())return ''
        const future=month>current()
        const selectedRate=prefs().rate?'Custom rate':selected()?esc(db.projects[db.selected]):'No project selected'
        const result=stats.projected==null?'Log a full workday to see a projection.':
            'Estimated month-end funds <b>'+money(stats.projected)+'</b> · '+money(Math.abs(stats.projected-view.target))+(stats.projected>=view.target?' over target':' short')
        const explanation=stats.worked?'Based on '+money(Math.round(stats.takeHome/stats.worked))+' take-home per worked day × '+countDays(stats.future.length)+' after today, plus available funds.':'Uses saved workdays before today.'
        return '<section class="outlookCard"><div class="line"><h2>'+icon('trend',19)+' Work outlook</h2>'+
            '<select id="period" aria-label="Projection period">'+[7,14,30].map(n=>'<option value="'+n+'" '+(stats.period===n?'selected':'')+'>Last '+n+' days</option>').join('')+'</select></div>'+
            '<p>'+result+'</p><small>'+explanation+'</small>'+
            '<button class="rateLink" id="changeRate"><span>'+selectedRate+'</span><b>'+(rate?money(rate)+'/hr':'Set rate')+' '+icon('edit',14)+'</b></button>'+
            (!future?'<button id="takeOff">'+icon('rest')+' '+(Plan.vacationAt(db.plan||Plan.empty(),today())?'Vacation today · View impact':isPlanned(db.plan||Plan.empty(),today())?'Can I take today off?':'Today is off · Compare')+'</button>':'')+'</section>'
    }

    function calendarView(plan){
        const list=days(month)
        let grid='<section class="planCalendar"><div class="line"><h2>Work &amp; due dates</h2><button id="markDays" class="flat">Plan workdays</button></div>'+
            '<small>Each day shows saved take-home pay plus outside income. Select a date to change your work schedule.</small>'+
            '<div class="planDays">'+['Sun','Mon','Tue','Wed','Thu','Fri','Sat'].map(d=>'<small>'+d+'</small>').join('')+
            '<i></i>'.repeat(atNoon(list[0]).getDay())
        for(const date of list){
            const trip=Plan.vacationAt(plan,date),off=!isPlanned(plan,date),data=accounts.byDate.get(date),due=view.rows.filter(g=>g.dueDate===date)
            const titles=due.map(g=>g.name+(g.paid?' (paid)':'')).join(', ')
            const caption=human(date)+(trip?' · '+trip.name:off?' · Day off':'')+(data?' · '+money(data.available):'')+(titles?' · '+titles:'')
            grid+='<button class="calendarCell'+(trip?' awayDay':off?' dayOff':'')+(date===today()?' now':'')+'" data-date="'+date+'" aria-pressed="'+(date===focusDate)+'" aria-label="'+esc(caption)+'" title="'+esc(caption)+'">'+
                '<span>'+Number(date.slice(-2))+(trip?'<em>Away</em>':off?'<em>Off</em>':'')+'</span>'+
                (data?'<b>'+money(data.available)+'</b>':'')+
                (due.length?'<small class="'+(due.every(g=>g.paid||g.complete)?'dueOkay':'dueOpen')+'">'+esc(due.length>1?due.length+' due':due[0].name)+'</small>':'')+'</button>'
        }
        const data=accounts.byDate.get(focusDate)||{net:0,outside:0,minutes:0}
        const on=isPlanned(plan,focusDate),trip=Plan.vacationAt(plan,focusDate)
        const due=view.rows.filter(g=>g.dueDate===focusDate)
        const income=plan.income.filter(g=>g.date===focusDate)
        const side='<section class="dateInfo"><h2>'+human(focusDate)+'</h2>'+
            '<div class="moneyLine"><span>Saved time</span><b>'+span(data.minutes)+'</b></div>'+
            '<div class="moneyLine"><span>Take-home pay</span><b>'+money(data.net)+'</b></div>'+
            '<div class="moneyLine"><span>Outside income</span><b>'+money(data.outside)+'</b></div>'+
            income.map(item=>'<button class="sourceItem" data-income="'+item.id+'"><span>'+esc(item.name)+'</span><b>'+money(item.cents)+' '+icon('edit',13)+'</b></button>').join('')+
            '<div class="moneyLine incomeTotal"><span>Available</span><b>'+money(data.net+data.outside)+'</b></div>'+
            '<h3>Due this day</h3>'+(due.length?due.map(g=>'<button class="dueLink" data-editgoal="'+g.id+'"><span>'+esc(g.name)+'</span><b>'+(g.paid?'Paid':g.complete?'Funded':money(g.goal-g.funded)+' left')+'</b></button>').join(''):'<small>No goals due.</small>')+
            '<div class="dayActions">'+(trip?'<button data-trip="'+trip.id+'">Vacation · '+esc(trip.name)+'</button>':'<button id="dayStatus">'+(on?'Mark day off':'Make a workday')+'</button>')+'<button id="viewLaps">View laps</button>'+
            (focusDate<=today()?'<button class="flat" id="addOutside">＋ Outside income</button>':'')+'</div></section>'
        return '<div class="planGrid">'+grid+'</div></section><div class="planSide">'+side+'</div></div>'
    }
    function render(){
        const plan=db.plan||Plan.empty(),rate=estimateRate(db,month===current()?today():month+'-01')
        view=allocate(plan,month,accounts)
        const stats=outlook(plan,view,accounts,today(),rate)
        const alert=stats.risks[0]
        let warning=''
        if(stats.perDay>1440)warning='<div class="planWarning">This plan needs more than 24 hours per workday. Check your rate, schedule and goals.</div>'
        if(alert&&month>=current()){
            warning+='<div class="planWarning"><b>'+alert.status+' · '+esc(alert.name)+'</b> &nbsp; '+money(alert.need)+
                ' needed to cover this and higher priorities by '+brief(alert.due)+'.'+(stats.risks.length>1?' &nbsp; +'+(stats.risks.length-1)+' more':'')+'</div>'
        }
        const pane=$('planContents'),id=document.activeElement?.id
        const shouldRefocus=id&&pane.contains(document.activeElement)
        pane.innerHTML=titleBar()+overview(stats,rate)+warning+vacationRows(plan)+
            (calendar?calendarView(plan):'<div class="planGrid">'+goalList(stats)+'<div class="planSide">'+incomeCard()+forecastCard(stats,rate)+'</div></div>')+
            '<small class="planPrivacy">Local planning only · No bank connection or transfers. Savings roll forward. Only saved work counts toward the plan.</small>'
        if(shouldRefocus)$(id)?.focus({preventScroll:true})
    }
    function handleClick(e){
        const btn=e.target.closest('button')
        if(!btn||busy)return
        const data=btn.dataset
        if(data.trip)return vacationForm(+data.trip)
        if(data.editgoal)return db.plan?.vacations?.some(t=>t.id===+data.editgoal)?vacationForm(+data.editgoal):editGoal(+data.editgoal)
        if(data.move)return choosePosition(+data.move)
        if(data.income)return editIncome(+data.income)
        if(data.date){focusDate=data.date;render()
            $('planContents').querySelector('[data-date="'+focusDate+'"]')?.focus({preventScroll:true})
            return
        }
        switch(btn.id){
            case 'asCalendar':calendar=true;break
            case 'asList':calendar=false;break
            case 'planPrev':setMonth(monthOffset(month,-1));break
            case 'planNext':setMonth(monthOffset(month,1));break
            case 'planNow':setMonth(current());break
            case 'planOptions':case 'changeRate':return options()
            case 'newGoal':case 'emptyGoal':return editGoal()
            case 'addOutside':return editIncome()
            case 'markDays':return schedule()
            case 'tripStart':return vacationForm()
            case 'takeOff':return todayOff()
            case 'viewLaps':day=atNoon(focusDate);show(false);return draw()
            case 'dayStatus':return updatePlan(p=>{p.schedule[focusDate]=!isPlanned(p,focusDate)})
            default:return
        }
        render()
    }
    function handleChange(e){
        const input=e.target
        if(input.dataset.paid){
            const id=+input.dataset.paid
            updatePlan(plan=>{
                const flags=new Set(plan.paid[month])
                if(input.checked)flags.add(id)
                else flags.delete(id)
                plan.paid[month]=[...flags]
            })
        }
        if(input.id==='period')updatePlan(plan=>plan.preferences.period=Number(input.value))
    }
    function choosePosition(id){
        const g=view.rows.find(row=>row.id===id)
        const drop=view.rows.map((row,i)=>'<option value="'+i+'" '+(g.id===row.id?'selected':'')+'>'+(i+1)+' · '+esc(row.name)+'</option>').join('')
        dialog('Move '+g.name,'<label>New priority<select id="moveIndex">'+drop+'</select></label>'+
            '<p class="hint">Funding follows this order from '+monthName(month)+' until you set another order.</p>','Move goal',()=>{
                const i=Number($('moveIndex').value)
                $('modal').close()
                reorder(id,i)
            })
    }
    const check=(id,name,checked)=>'<label class="planCheck"><input id="'+id+'" type="checkbox" '+(checked?'checked':'')+'>'+name+'</label>'
    const cashField=(id,value,required=true)=>'<input type="number" id="'+id+'" min="0.01" max="99999999.99" step="0.01" placeholder="0.00" '+(required?'required':'')+' value="'+(value?decimal(value):'')+'">'
    const removeButton=title=>'<button type="button" class="flat danger" id="removeItem">'+title+'</button>'
    function readName(){
        const name=$('itemName').value.trim()
        if(!name)throw Error('Enter a name.')
        return name
    }

    function editGoal(id=null){
        const g=view.rows.find(row=>row.id===id),saving=g?.kind==='savings'
        const text='<label>Goal name<input required autofocus maxlength="90" placeholder="Rent, groceries, vacation…" id="itemName" value="'+esc(g?.name||'')+'"></label>'+
            '<label>Type<select id="goalKind" '+(g?'disabled':'')+'><option value="bill">Bill or expense</option><option value="savings" '+(saving?'selected':'')+'>Savings target</option></select></label>'+
            '<div class="goalFormPair"><label><span id="goalValueTitle">Amount (USD)</span>'+cashField('goalValue',g?.cents)+'</label>'+
            '<label>Due day <small>Optional</small><input value="'+(g?.due||(calendar?Number(focusDate.slice(-2)):'')||'')+'" type="number" id="goalDue" min="1" max="31" step="1" placeholder="1 – 31"></label></div>'+
            '<div id="monthlyOptions">'+check('goalRepeat','Repeat every month',g?.repeat??true)+'</div>'+
            '<div id="savingOptions" hidden><label>Monthly limit (USD) <small>Optional</small>'+cashField('savingLimit',g?.limit,false)+'</label>'+
            '<small>Fund up to this amount each month. Leave it blank to use the entire remaining target. Savings carry forward until covered.</small></div>'+
            '<div class="info">Applies from '+monthName(month)+'. Earlier months stay as they were. Due days beyond the end of a month use the last day.</div>'+
            (g?removeButton('Remove goal…'):'')
        dialog(g?'Edit goal':'Add goal',text,g?'Save goal':'Add goal',()=>{
            const kind=$('goalKind').value,save=kind==='savings'
            updatePlan(plan=>{
                const fields={name:readName(),cents:Plan.parseCash($('goalValue').value),due:Number($('goalDue').value||0),
                    repeat:save||$('goalRepeat').checked,limit:save&&$('savingLimit').value?Plan.parseCash($('savingLimit').value):0}
                if(fields.limit>fields.cents)throw Error('The monthly limit cannot exceed the savings target.')
                if(save&&g&&fields.cents<g.saved)throw Error('This target is below savings already carried forward.')
                Plan.revise(plan,month,kind,fields,id)
            },g?'Goal updated.':'Goal added.')
        })
        function sync(){
            const save=$('goalKind').value==='savings'
            $('monthlyOptions').hidden=save
            $('savingOptions').hidden=!save
            $('savingLimit').disabled=!save
            $('goalValueTitle').textContent=save?'Total target (USD)':'Amount (USD)'
        }
        $('goalKind').onchange=sync
        sync()
        if(g)$('removeItem').onclick=()=>{
            if(confirm('Remove “'+g.name+'” from '+monthName(month)+' and every later month, including future edits? Earlier months are kept. Funding for the affected months will be recalculated.')){
                updatePlan(p=>Plan.retire(p,month,id),'Goal removed.')
            }
        }
    }
    function editIncome(id=null){
        const item=db.plan?.income.find(i=>i.id===id)
        const date=item?.date||(calendar?focusDate:month===current()?today():month+'-01')
        if(date>today())return message('Record outside income once you receive it.')
        const maxDate=month===current()?today():month+'-'+pad(daysIn(month))
        dialog(item?'Edit outside income':'Add outside income',
            '<label>Source<input required autofocus id="itemName" maxlength="90" placeholder="e.g. Freelance payment" value="'+esc(item?.name||'')+'"></label>'+
            '<label>Available amount (USD)'+cashField('extraValue',item?.cents)+'</label>'+
            '<label>Received on<input type="date" required min="'+month+'-01" max="'+maxDate+'" id="extraDate" value="'+date+'"></label>'+
            '<p class="info">Enter what you can use after any deductions. Only add money earned outside Lapdesk. Adding a payout for tracked work would count it twice.</p>'+
            (item?removeButton('Delete income…'):''),item?'Save changes':'Add income',()=>{
                updatePlan(plan=>{
                    const data={date:$('extraDate').value,name:readName(),cents:Plan.parseCash($('extraValue').value)}
                    if(!Plan.validDate(data.date)||data.date>today()||monthOf(data.date)!==month)throw Error('Choose a date in this month up to today.')
                    if(item)Object.assign(plan.income.find(i=>i.id===id),data)
                    else plan.income.push({...data,id:++plan.serial})
                },item?'Income updated.':'Outside income added.')
            })
        if(item)$('removeItem').onclick=()=>{
            if(confirm('Remove '+money(item.cents)+' from “'+item.name+'”? Your goals will be recalculated.')){
                updatePlan(p=>p.income=p.income.filter(i=>i.id!==id),'Income removed.')
            }
        }
    }
    function options(){
        const settings=prefs()
        const name=selected()?esc(db.projects[db.selected]):'No project selected'
        const date=month===current()?today():month+'-01'
        const currentRate=selected()?.book[date]?.rate??selected()?.rate
        const body='<label>Hourly rate for work estimates<select id="rateMode">'+
            '<option value="auto">Selected project · '+name+' ('+money(currentRate)+'/hr)</option>'+
            '<option value="custom" '+(settings.rate?'selected':'')+'>Custom hourly rate</option></select></label>'+
            '<label id="customBox">Hourly rate before withholdings (USD)<input type="number" min="0.01" max="99999.99" step="0.01" required id="customRate" value="'+decimal(settings.rate)+'"></label>'+
            '<div class="info">Estimates use 40% of the hourly rate and round up to whole minutes. Actual earnings follow your project’s saved daily rate and rounding rule.</div>'+
            '<label>Usual work schedule<select id="weekMode"><option value="all">Every day</option><option value="business" '+(settings.weekdays?'selected':'')+'>Monday to Friday</option></select></label>'+
            '<small>Calendar overrides take priority. Use Plan workdays to reset a month.</small>'+
            check('liveGoals','Show funding progress below the timer',settings.live)+
            check('markDue','Mark due dates on the timer calendar',settings.dueMarks)+
            check('milestones','Celebrate newly funded goals in Lapdesk',settings.celebrate)
        dialog('Plan settings',body,'Save settings',()=>{
            updatePlan(p=>{
                const rate=$('rateMode').value==='custom'?rateCents($('customRate').value):null
                if(rate===0)throw Error('Enter an hourly rate above zero.')
                Object.assign(p.preferences,{live:$('liveGoals').checked,dueMarks:$('markDue').checked,celebrate:$('milestones').checked,weekdays:$('weekMode').value==='business',rate})
            },'Plan settings saved.')
        })
        const toggle=()=>{
            $('customBox').hidden=$('rateMode').value==='auto'
            $('customRate').disabled=$('customBox').hidden
        }
        $('rateMode').onchange=toggle
        toggle()
    }

    function schedule(){
        dialog('Plan workdays','<p class="hint">Choose a schedule for '+monthName(month)+'. This replaces individual day choices for this month. It leaves work records untouched.</p>'+
            '<label>Workdays<select id="scheduleMode"><option value="default">Use my usual schedule</option><option value="week">Monday to Friday</option><option value="every">Every day</option><option value="none">No days</option></select></label>',
            'Apply',()=>{
                const mode=$('scheduleMode').value
                updatePlan(p=>{
                    for(const d of days(month)){
                        if(mode==='default')delete p.schedule[d]
                        else p.schedule[d]=mode==='every'||mode==='week'&&![0,6].includes(atNoon(d).getDay())
                    }
                },'Workdays updated.')
            })
    }
    function renderDeadlines(now,off){
        const target=$('restDeadlines')
        if(!target||!$('modal').open)return
        const ending=Plan.endingSoon(db,now)
        const date=localDate(now),tomorrow=localDate(start(new Date(now),1))
        let html=''
        if(ending.length){
            const heading=ending.length===1?'1 project ends within 48 hours':ending.length+' projects end within 48 hours'
            html='<b class="riskHeader">'+icon('calendar',17)+' '+heading+'</b><div class="restList" tabindex="0" aria-label="Upcoming project deadlines">'
            let group=''
            for(const deadline of ending){
                const {p,due,withinDay,urgent}=deadline
                const label=withinDay?'Next 24 hours':'In 24–48 hours'
                if(label!==group){group=label;html+='<div class="riskGroup">'+label+'</div>'}
                const d=localDate(due)
                const dayName=d===date?'Today':d===tomorrow?'Tomorrow':brief(d)
                const timeLabel=urgent?' · '+new Date(due).toLocaleTimeString('en-US',{hour:'numeric',minute:'2-digit'}):''
                html+='<div class="deadlineRow'+(urgent?' urgent':'')+'"><strong>'+esc(db.projects[p])+'</strong>'+
                    '<span>'+dayName+timeLabel+'</span></div>'
            }
            html+='</div><div class="riskAdvice">Task deadlines keep running on days off. Check these projects before you decide.</div>'
        }
        if(target.dataset.last!==html){
            target.innerHTML=html
            target.dataset.last=html
            target.hidden=!html
        }
        $('confirm').textContent=off?'Make today a workday':ending.length?'Take today off anyway':'Take today off'
    }
    function tickDeadlines(now){
        const target=$('restDeadlines')
        if(target&&$('modal').open)renderDeadlines(now,target.dataset.off==='true')
    }
    function vacationRows(plan){
        const trips=(plan.vacations||[]).filter(v=>monthOf(v.from)<=month&&monthOf(v.to)>=month).sort((a,b)=>a.from.localeCompare(b.from))
        return trips.map(v=>'<button class="vacationLink" data-trip="'+v.id+'"><strong>'+icon('vacation',18)+' '+esc(v.name)+'</strong><span>'+human(v.from)+' – '+human(v.to)+' &nbsp; · &nbsp; View impact '+icon('next',15)+'</span></button>').join('')
    }
    function vacationForm(id=null){
        const existing=db.plan?.vacations?.find(v=>v.id===id)
        if(id&&!existing)return
        const initial=calendar&&focusDate>=today()?focusDate:month>current()?month+'-01':today()
        const from=existing?.from||initial,to=existing?.to||localDate(start(atNoon(from),6))
        const fields='<label>Vacation name<input id="tripName" required autofocus maxlength="90" value="'+esc(existing?.name||'Vacation')+'"></label>'+
            '<div class="tripFields"><label>First day off<input type="date" required id="tripFrom" min="'+(existing?.from<today()?existing.from:today())+'" value="'+from+'"></label>'+
            '<label>Last day off<input type="date" required id="tripTo" value="'+to+'"></label>'+
            '<label>Extra trip cost (USD)<input type="number" min="0" max="99999999.99" step="0.01" placeholder="Optional" id="tripCost" value="'+(existing?.cost?decimal(existing.cost):'')+'"></label>'+
            '<label>Usual hours per day<input type="number" min="0.01" max="24" step="0.01" placeholder="Use recent workdays" id="tripHours" value="'+(existing?.hours||'')+'"></label></div>'+
            '<small>Enter only costs you still need to fund. This adds one goal in the departure month. Leave it blank if you’ve already budgeted for the trip.</small>'+
            '<div id="tripImpact" aria-live="polite"></div>'+
            '<small>Dates include both days. Time off changes your work schedule only. Project deadlines and timers keep running.</small>'+
            (existing?'<div>'+removeButton('Remove vacation…')+'</div>':'')
        function value(){
            const name=$('tripName').value.trim(),cost=$('tripCost').value
            if(!name)throw Error('Enter a vacation name.')
            return {id,name,from:$('tripFrom').value,to:$('tripTo').value,hours:Number($('tripHours').value||0),cost:Number(cost)>0?Plan.parseCash(cost):0}
        }
        dialog(existing?'Vacation impact':'Plan a vacation',fields,existing?'Save vacation':'Add vacation',async()=>{
            try{
                const trip=value()
                Plan.tripImpact(db,trip,accounts,Date.now())
                if(await updatePlan(plan=>Plan.setTrip(plan,trip),'Vacation saved. Work records are unchanged.')){
                    if(month<monthOf(trip.from)||month>monthOf(trip.to)){
                        setMonth(monthOf(trip.from),trip.from)
                        render()
                    }
                }
            }catch(e){message(e.message)}
        })
        $('modal').classList.add('tripDialog')
        if(existing)$('removeItem').onclick=async()=>{
            if(!confirm('Remove “'+existing.name+'” and its extra cost from the plan? Your earlier day-by-day schedule will return. Saved work stays intact.'))return
            await updatePlan(plan=>{
                plan.vacations=plan.vacations.filter(v=>v.id!==id)
                for(const map of [plan.orders,plan.paid])for(const key in map)map[key]=map[key].filter(i=>i!==id)
            },'Vacation removed.')
        }
        const perDay=s=>!s.remaining.length&&s.minutes!==0?'No days left':s.perDay==null?'Set rate':span(s.perDay)
        function previewTrip(){
            $('formError').textContent=''
            const panel=$('tripImpact')
            try{
                const trip=value()
                if(!['tripFrom','tripTo','tripHours','tripCost'].every(id=>$(id).validity.valid))throw Error('Check your dates, extra cost and usual work hours.')
                const {months,workdays,missed,upcoming}=Plan.tripImpact(db,trip,accounts,Date.now())
                const lostLabel=workdays===1?'workday away':'workdays away'
                let html='<div class="impactTotal"><div><b>'+workdays+'</b><small>'+lostLabel+'</small></div><div><b>'+money(missed)+'</b><small>Est. take-home missed</small></div>'+
                    '<div><b>'+money(missed==null?null:missed+trip.cost)+'</b><small>Including extra cost</small></div></div>'
                html+='<small>'+(missed==null?'Set a rate and usual hours, or log a full workday to estimate missed earnings.':
                    trip.hours&&months.every(m=>m.rate)?'Uses '+trip.hours+' hours per planned workday at 40% of gross pay.':'Uses recent take-home pay per worked day where no hours or rate are set.')+
                    ' Already planned days off are excluded. Missed income is an estimate and is never deducted from your balance.</small>'
                for(const row of months){
                    const {m,normal,away,due}=row
                    html+='<div class="tripMonth"><b>'+monthName(m)+'</b><span>'+normal.remaining.length+' → '+away.remaining.length+' workdays</span>'+
                        '<strong>'+perDay(normal)+' → '+perDay(away)+' / day</strong></div>'
                    if(row.gap&&!away.remaining.length)html+='<p class="tripRisk">'+money(row.gap)+' left to cover with no planned workdays remaining.</p>'
                    else if(away.perDay>1440)html+='<p class="tripRisk">This target needs more than 24 hours per workday.</p>'
                    for(const goal of due)html+='<p class="tripRisk">'+esc(goal.name)+' · due '+brief(goal.dueDate)+' · '+(goal.complete?'Funded':money(goal.goal-goal.funded)+' left')+'</p>'
                }
                if(upcoming.length){
                    html+='<div class="planWarning"><b>Project deadlines to check</b>'
                    for(const row of upcoming)html+='<div class="deadlineRow"><strong>'+esc(db.projects[row.p])+'</strong><span>'+(row.after?'Within 48h of return':'During vacation')+' · '+human(localDate(row.end))+'</span></div>'
                    html+='</div>'
                }
                panel.innerHTML=html
            }catch(error){
                panel.textContent=error.message
            }
        }
        $('tripFrom').onchange=()=>{
            if($('tripTo').value<$('tripFrom').value)$('tripTo').value=$('tripFrom').value
            previewTrip()
        }
        for(const input of $('form').querySelectorAll('input'))input.oninput=previewTrip
        previewTrip()
    }
    function todayOff(){
        const date=today(),p=db.plan||Plan.empty(),off=!isPlanned(p,date)
        const vacation=Plan.vacationAt(p,date)
        if(vacation)return vacationForm(vacation.id)
        const onPlan={...p,schedule:{...p.schedule,[date]:true}}
        const rate=estimateRate(db,date)
        const base=outlook(onPlan,view,accounts,date,rate)
        const alt=outlook(onPlan,view,accounts,date,rate,true)
        const col=(headline,stats)=>'<div><small>'+headline+'</small><b>'+span(stats.perDay)+'</b><small>per day · '+countDays(stats.remaining.length)+'</small></div>'
        const increased=alt.perDay-base.perDay
        let result=!view.gap?'All current goals are covered.':
            !alt.remaining.length?'Today is your last planned workday. Taking it off leaves no scheduled time to cover '+money(view.gap)+'.':
            !rate?'Choose an hourly rate in Plan settings to compare workloads.':
            'Taking today off adds about '+increased+' minute'+(increased===1?'':'s')+' to each remaining planned day.'
        if(alt.perDay>1440)result+=' That would require more than 24 hours per day.'
        const risk=alt.risks[0]
        const note=risk?'<p class="planWarning">Check '+esc(risk.name)+' · due '+brief(risk.due)+'. '+money(risk.need)+' needed including higher priorities.</p>':''
        dialog('Can I take today off?', '<div id="restDeadlines" role="status" data-off="'+off+'" hidden></div><p class="hint">'+money(view.gap)+' left for '+monthName(month)+'. All saved work counts, including today’s.</p>'+
            '<div class="compareDays">'+col('With today',base)+col('Without today',alt)+'</div><p class="info">'+result+'</p>'+note+
            '<small>Changes your calendar only. An open work timer keeps running.</small>',off?'Make today a workday':'Take today off',()=>{
                if(date!==today())return message('The date changed. Reopen this comparison.')
                updatePlan(plan=>{plan.schedule[date]=off},off?'Today is a workday.':'Today marked off.')
            })
        $('modal').classList.add('restDialog')
        renderDeadlines(Date.now(),off)
        $('cancel').focus()
    }
    return {init,update,celebrate,dueDays,tickDeadlines}
})()
