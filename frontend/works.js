function block(ctx, id) {
  return ctx.catalog.blocks.find(b => b.id === id)?.en ?? '—'
}

function stages(t) {
  return [
    ['physical',t('Built','கட்டுமானம்')],
    ['measured',t('Measured','அளவீடு')],
    ['verified',t('Verified','சரிபார்ப்பு')],
    ['quality',t('QC cleared','தரச் சோதனை')],
    ['submitted',t('Filed','சமர்ப்பிப்பு')],
    ['approved',t('Approved','ஒப்புதல்')],
    ['paid',t('Paid','செலுத்தியது')]
  ]
}

function status(ctx, state) {
  const {t,esc,label} = ctx
  const translations = {
    eligible_unbilled:'பட்டியலிடத் தகுதி', verification_pending:'சரிபார்ப்பு நிலுவை',
    measurement_pending:'அளவீடு நிலுவை', not_due:'இன்னும் நேரம் உள்ளது', evidence_missing:'சான்று தேவை',
    uncertain:'உறுதியற்றது', covered:'பட்டியலிடப்பட்டது', reserved:'ஒதுக்கப்பட்டது', disputed:'சர்ச்சை',
    unsupported:'ஆதரிக்கப்படவில்லை', eligible_provisional:'தற்காலிகத் தகுதி', revision_required:'திருத்தம் தேவை',
    current:'நடப்பு', stale:'பழைய தரவு', missing:'முழுமையில்லை', degraded:'தடை', conflict:'முரண்பாடு'
  }
  const positive = ['current','eligible_unbilled'].includes(state)
  return `<span class="badge ${positive?'positive':''}">${esc(t(label(state),translations[state]))}</span>`
}

function heatmap(ctx,rows) {
  const {t,esc,link,action} = ctx
  const columns = stages(t)
  const modes = {block:t('Block','வட்டாரம்'),scheme:t('Scheme','திட்டம்'),work:t('Work','பணி')}
  function table(mode) {
    const groups = new Map()
    for (const row of rows) {
      const key = mode === 'block' ? block(ctx,row.blockId) : mode === 'scheme' ? row.scheme : row.code
      if (!groups.has(key)) groups.set(key,[])
      groups.get(key).push(row)
    }
    function cells(title,items) {
      const cells = columns.map(([stage,name]) => {
        const count = items.filter(item => item[stage]).length
        const shade = count === items.length ? 5 : Math.ceil(4*count/items.length)
        const description = esc(`${title} · ${name} · ${count}/${items.length}`)
        return `<td><button type="button" class="heat h${shade}" aria-label="${description}" aria-pressed="false"
          data-stage="${stage}" data-row="${esc(title)}" title="${description}">${count}</button></td>`
      })
      return `<tr><th scope="row">${esc(title)} <small>${items.length}</small></th>${cells.join('')}</tr>`
    }
    const total = t('All works','அனைத்தும்')
    const entries = [...groups.entries()].sort(([a],[b]) => a.localeCompare(b))
    const wrap = document.querySelector('#matrix')
    wrap.innerHTML = `<table><thead><tr><th scope="col">${modes[mode]}</th>
      ${columns.map(([,name]) => `<th scope="col">${name}</th>`).join('')}</tr></thead>
      <tbody>${entries.map(([key,items]) => cells(key,items)).join('')}</tbody>
      <tfoot>${cells(total,rows)}</tfoot></table>`
    const detail = document.querySelector('#drill')
    detail.hidden = true
    wrap.onclick = event => {
      const cell = event.target.closest('[data-stage]')
      if (!cell) return
      const {stage,row} = cell.dataset
      const group = cell.closest('tfoot') ? rows : groups.get(row)
      const selected = cell.getAttribute('aria-pressed') === 'true'
      wrap.querySelector('[aria-pressed=true]')?.setAttribute('aria-pressed','false')
      detail.hidden = selected
      if (selected) return
      cell.setAttribute('aria-pressed','true')
      const name = columns.find(([key]) => key === stage)[1]
      detail.innerHTML = `<h3>${esc(row)} · ${name}</h3><div class="grid">${[true,false].map(done => {
        const works = group.filter(item => item[stage] === done)
        return `<div class="stack"><strong>${done?t('Reached','முடிந்தவை'):t('Pending','நிலுவை')} · ${works.length}</strong>
          ${works.map(w => link('work',w.id,w.code+' · '+w.name,'text-link')).join('')}</div>`
      }).join('')}</div>`
    }
  }
  const controls = Object.entries(modes).map(([mode,title]) => action(title,event => {
    const group = event.target.parentElement
    group.querySelectorAll('button').forEach(button => button.setAttribute('aria-pressed',button===event.target))
    table(mode)
  },'mode')).join('')
  // Mount only after the route has installed its markup.
  const mount = () => {
    document.querySelector('#heatmap .mode')?.setAttribute('aria-pressed','true')
    table('block')
  }
  ctx.onMount(mount)
  return `<section id="heatmap" class="panel stack"><div class="between"><div>
    <h2>${t('Stage completion','நிலை வாரியான முன்னேற்றம்')}</h2>
    <p class="muted small">${t('Select a cell to see completed and pending works.','முடிந்த மற்றும் நிலுவைப் பணிகளைக் காண ஒரு கட்டத்தைத் தேர்வு செய்யவும்.')}</p></div>
    <div class="segmented">${controls}</div></div>
    <div class="table-wrap" id="matrix" tabindex="0"></div>
    <div id="drill" class="stack" aria-live="polite" hidden></div>
    <div class="between small muted"><details><summary>${t('How stages are counted','நிலைகளின் கணக்கீடு')}</summary>
    <p>${t('Each column counts distinct works independently. Built means 100% physical progress. Measured needs a positive quantity. Verified requires a current check. QC includes exemptions. Filed and approved count works with at least one qualifying claim. Paid requires full, undisputed net credit for every approved claim. Counts include last reported values when records are stale or incomplete.','ஒவ்வொரு கட்டத்திலும் பணிகள் தனித்தனியே கணக்கிடப்படும். கட்டுமானம் 100%, அளவீடு பூச்சியத்திற்கு மேல், நடப்புச் சரிபார்ப்பு, தர அங்கீகாரம் அல்லது விலக்கு, குறைந்தது ஒரு சமர்ப்பிப்பு அல்லது ஒப்புதல், ஒப்புதல் பெற்ற அனைத்திற்கும் முழுப் பணம். பழைய தரவும் அடங்கும்.')}</p></details>
    <div class="legend">0% ${[0,1,2,3,4,5].map(i => `<i class="h${i}"></i>`).join('')} 100%</div></div>
    </section>`
}

export async function overview(ctx) {
  const {t,esc,date,money,link} = ctx
  const data = await ctx.get('dashboard')
  const rows = data.progress
  const flagged = rows.filter(w => w.freshness.state!=='current')
  const metrics = [
    [t('Registered works','மொத்தப் பணிகள்'),data.works,`${data.ongoingWorks} ${t('ongoing','நடைபெறுகிறது')}`,'works'],
    [t('Eligible unbilled','பட்டியலிடத் தகுதி'),money(data.unbilledPaise),`${data.eligibleUnbilled} ${t('eligible','தகுதி')}`,'works','eligible_unbilled'],
    [t('Outstanding','செலுத்த வேண்டியது'),money(data.outstandingPaise),`${data.pendingClaims} ${t('open claims','நிலுவைப் பட்டியல்கள்')}`,ctx.can('finance')?'finance':'claims'],
    [t('Delayed works','தாமதமான பணிகள்'),data.delayedWorks,t(`${data.overdueClaims} overdue claims · ${data.overdueTasks} tasks`,`${data.overdueClaims} பட்டியல்கள் · ${data.overdueTasks} பணிகள்`),'tasks','overdue']
  ]
  return `<div class="between small muted"><div class="row">${data.sources.map(s =>
    `${esc(s.source)} ${status(ctx,s.state)}`).join('')}</div>${t('As of','நேரம்')} ${date(data.asOf)} IST</div>
    ${flagged.length ? `<div class="warning">${t(`${flagged.length} ${flagged.length === 1 ? 'work has' : 'works have'} incomplete or outdated data.`,`${flagged.length} பணிகளின் தரவைச் சரிபார்க்கவும்.`)} ${link('works','flagged',t('Review','பார்க்க'),'text-link')}</div>` : ''}
    <div class="metrics">${metrics.map(([title,value,caption,route,id]) =>
      `<a class="panel stat" href="#${route}${id?'/'+id:''}"><span>${title}</span><strong>${value}</strong><small>${caption}</small></a>`).join('')}</div>
    ${data.provisionalWorks?`<div class="warning">${t('Provisional','தற்காலிகம்')} · ${data.provisionalWorks} · ${money(data.provisionalUnbilledPaise)}</div>`:''}
    ${rows.length ? heatmap(ctx,rows) : `<p>${t('No works in this assignment.','இந்த நியமனத்தில் பணிகள் இல்லை.')}</p>`}
    <section class="panel stack"><div class="between"><h2>${t('Works register','பணிப் பதிவேடு')}</h2>
      ${link('works','',t('View all →','அனைத்தும் →'),'text-link')}</div>${workList(ctx,rows.slice(0,5))}</section>`
}

function workList(ctx,rows) {
  const {esc,t} = ctx
  return rows.map(w => `<a class="work-row" href="#work/${w.id}">
    <div><small>${esc(w.code)} · ${esc(block(ctx,w.blockId))} · ${esc(w.scheme)}</small>
    <strong>${esc(w.name)}</strong></div>
    <div class="physical"><progress max="10000" value="${w.physicalBps}" aria-label="${t('Physical progress','கட்டுமானம்')}"></progress> ${w.physicalBps/100}%</div>
    <div>${status(ctx,w.eligibility)} ${w.freshness.state==='current'?'':status(ctx,w.freshness.state)}</div><b>›</b></a>`).join('')
}

export async function register(ctx) {
  const {id,t,esc,action} = ctx
  const {progress} = await ctx.get('dashboard')
  const options = values => [...new Set(values)].sort().map(value =>
    `<option value="${esc(value)}">${esc(ctx.label(value))}</option>`).join('')
  let limit = 25
  function show() {
    const {search,area,scheme,state} = document.querySelector('#filters').elements
    const query = search.value.toLowerCase().trim()
    const matches = progress.filter(w =>
      [w.name,w.code,w.scheme].join(' ').toLowerCase().includes(query) &&
      (!area.value || area.value===block(ctx,w.blockId)) && (!scheme.value || scheme.value===w.scheme) &&
      (!state.value || (state.value==='flagged' ? w.freshness.state!=='current' : state.value===w.eligibility)))
    document.querySelector('#results').innerHTML = matches.length ? workList(ctx,matches.slice(0,limit))
      : `<p class="muted">${t('No matching works.','பொருந்தும் பணிகள் இல்லை.')}</p>`
    document.querySelector('#count').textContent = `${Math.min(limit,matches.length)} / ${matches.length} ${t('works','பணிகள்')}`
    document.querySelector('.load-more').hidden = matches.length<=limit
  }
  ctx.onMount(() => {
    const filter = document.querySelector('#filters')
    if (id) filter.elements.state.value = id
    filter.oninput = () => { limit=25; show() }
    filter.onsubmit = event => event.preventDefault()
    show()
  })
  const all = `<option value="">${t('All','அனைத்தும்')}</option>`
  return `<section class="panel stack"><form class="grid" id="filters">
    <label>${t('Search works','பணிகளைத் தேடு')}<input type="search" name="search" placeholder="${t('Name or code','பெயர் அல்லது குறியீடு')}"></label>
    <label>${t('Block','வட்டாரம்')}<select name="area">${all}${options(progress.map(w=>block(ctx,w.blockId)))}</select></label>
    <label>${t('Scheme','திட்டம்')}<select name="scheme">${all}${options(progress.map(w=>w.scheme))}</select></label>
    <label>${t('Status','நிலை')}<select name="state">${all}<option value="flagged">${t('Check data','தரவு சோதனை')}</option>
      ${options(['eligible_unbilled',...progress.map(w=>w.eligibility)])}</select></label></form>
    <strong id="count" aria-live="polite"></strong><div id="results"></div>
    ${action(t('Show more','மேலும் காட்டு'),()=>{limit+=25;show()},'secondary load-more')}</section>`
}

export async function detail(ctx) {
  const {id,t,esc,label,link,money,date,all,get} = ctx
  const path = 'works/'+id
  const eligibility = all(path+'/eligibility').catch(error => {
    if (error.code === 'REFRESH') return []
    throw error
  })
  const [work,decisions,agreements,tasks,history] = await Promise.all([
    get(path),eligibility,all(path+'/agreements'),all(path+'/tasks'),all(path+'/history')])
  const decision = decisions[0]
  const labels = {verifiedQty:t('Verified','சரிபார்ப்பு'),coveredQty:t('Billed','பட்டியலிட்டது'),
    reservedQty:t('Reserved','ஒதுக்கப்பட்டது'),freeQty:t('Available','மீதம்')}
  return `<div class="between">${link('works','',t('← Register','← பதிவேடு'),'text-link')}${status(ctx,work.freshness.state)}</div>
    <section class="panel stack"><div class="between"><h2>${esc(work.code)} · ${esc(work.name)}</h2>
    ${decision ? status(ctx,decision.state) : ''}</div><p>${esc(block(ctx,work.blockId))} · ${esc(work.scheme)} · ${esc(label(work.basis))} · ${money(work.estimatePaise)}</p>
    <p>${t('Physical progress','கட்டுமானம்')} · ${work.physicalBps/100}%</p>
    <div class="row">${link('measurements',id,t('Measurements','அளவீடுகள்'))}${link('evidence',id,t('Evidence','சான்றுகள்'))}
    ${link('tasks',id,t('Tasks','பணிகள்'))}${link('claims',id,t('Claims','பட்டியல்கள்'),'button')}</div></section>
    <section class="panel stack"><h2>${t('Billing eligibility','பட்டியல் தகுதி')}</h2>
      ${decision ? `${decision.blockers.map(b=>`<p class="warning">${esc(b.reason)} · ${esc(b.action)}</p>`).join('')}
      ${decision.provisional?`<p class="warning">${t('Provisional value only','தற்காலிக மதிப்பு')}</p>`:''}
      ${decision.lines.map(line=>`<div class="metrics">${Object.entries(labels).map(([key,text])=>
        `<div>${text}<h3>${esc(line[key])} ${esc(line.unit)}</h3></div>`).join('')}</div>`).join('')}
      <div class="between"><strong>${t('Potential gross','மொத்த மதிப்பு')}</strong><span class="metric">${money(decision.grossPaise)}</span></div>` :
      `<p class="warning">${t('The API is reassessing eligibility. Refresh to check the latest decision.','தகுதி மறுமதிப்பீட்டில் உள்ளது. சமீபத்திய முடிவைப் புதுப்பிக்கவும்.')}</p>`}
      ${agreements.map(a=>`<p>${t('Agreement','ஒப்பந்தம்')} · ${esc(a.reference)} · ${a.items.map(item=>`${esc(item.capQty)} ${esc(item.unit)} × ${money(item.unitRatePaise)}`).join(', ')}</p>`).join('')}
      <small>${esc(work.freshness.source)} · ${date(work.freshness.completeThrough)} IST</small></section>
    <section class="panel stack"><h2>${t('Custody','பொறுப்பு')}</h2>${tasks.map(task =>
      link('task',task.id,`${label(task.stage)} · ${task.action} · ${label(task.state)}`,'text-link')).join('')||'—'}</section>
    <section class="panel stack"><h2>${t('Activity','செயல்பாடு')}</h2>
    ${history.map(item=>`<div><small>${date(item.at)} · ${esc(item.type)}</small><p>${esc(item.reason)}</p></div>`).join('')||'—'}</section>`
}
