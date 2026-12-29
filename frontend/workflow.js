// Every write closes over the exact resource version displayed by this render.
export async function render(ctx) {
  const { route, id, me, catalog, can, t, esc, label, money, date, link, form,
    action, all, get, write, go, refresh, toast } = ctx;
  const operational = me.mode === 'test';
  const mine = assignment => me.assignmentIds.includes(assignment);
  const officers = catalog.assignments;
  const officer = id => officers.find(person => person.id === id)?.displayName || id;
  const badge = code => `<span class="badge">${esc(label(code))}</span>`;
  const note = text => `<p class="muted">${esc(text)}</p>`;
  const empty = () => note(t('No records yet', 'பதிவுகள் இல்லை'));
  const panel = content => `<section class="panel stack">${content}</section>`;
  const cards = (rows, card) => rows.map(card).join('') || empty();
  const field = (name, title, type = 'text', attrs = '') =>
    `<label>${esc(title)}<input required name="${name}" type="${type}" maxlength="500" ${attrs}></label>`;
  const select = (name, title, choices) =>
    `<label>${esc(title)}<select required name="${name}">
      ${choices.map(([value, text]) => `<option value="${esc(value)}">${esc(text)}</option>`).join('')}
    </select></label>`;
  const destination = (people = officers, name = 'assignmentId') =>
    select(name, t('Recipient', 'பெறுநர்'), [['', t('Choose an officer', 'அலுவலரைத் தேர்வு செய்க')],
      ...people.map(p => [p.id, p.displayName + ' · ' + p.role.toUpperCase()])]);
  const time = (name, title) => field(name, title, 'datetime-local');
  const iso = value => new Date(value).toISOString();
  const reason = field('reason', t('Reason', 'காரணம்'));
  const notes = field('note', t('Note', 'குறிப்பு'));
  const decision = select('accept', t('Decision', 'முடிவு'), [
    ['', t('Choose a decision', 'முடிவைத் தேர்வு செய்க')],
    ['yes', t('Accept', 'ஏற்கவும்')], ['no', t('Reject', 'நிராகரி')]
  ]);

  function command(title, inputs, path, version, body, next) {
    const submit = form(inputs, async data => {
      const values = Object.fromEntries(data);
      for (const [key, value] of Object.entries(values)) {
        if (typeof value === 'string') values[key] = value.trim();
      }
      if (!confirm(title + '?')) return;
      const payload = await body(values, data);
      const result = await write(path, payload, version);
      toast(t('Saved', 'சேமிக்கப்பட்டது'));
      return next ? next(result) : refresh();
    }, title);
    return `<details class="panel"><summary>${esc(title)}</summary>${submit}</details>`;
  }

  function proof(rows, required = true, selected = []) {
    const accepted = rows.filter(row => row.state === 'accepted');
    if (!accepted.length) return '';
    return `<label>${t('Accepted evidence', 'ஏற்ற சான்றுகள்')}
      <select name="proof" multiple size="${Math.min(4, Math.max(2, accepted.length))}" ${required ? 'required' : ''}>
      ${accepted.map(row => `<option value="${esc(row.id)}" ${selected.includes(row.id) ? 'selected' : ''}>
        ${esc(row.kind)} · ${esc(row.id.slice(0, 8))}</option>`).join('')}
      </select></label>`;
  }
  const evidenceIds = data => data.getAll('proof');
  const proofNeeded = workId => panel(note(t('An accepted document is required.', 'ஏற்கப்பட்ட சான்று தேவை.')) +
    link('evidence', workId, t('View evidence', 'சான்றுகளைக் காண்க')));

  function workHeading(work) {
    return `<div class="between"><h2>${esc(work.code)} · ${esc(work.name)}</h2>
      ${link('work', work.id, t('Work details', 'பணி விவரம்'))}</div>`;
  }

  function history(events) {
    return panel(`<h2>${t('History', 'வரலாறு')}</h2>` + cards(events, event =>
      `<article><small class="muted">${date(event.at)} · ${esc(event.actorRef)}</small>
      <div><strong>${esc(event.type)}</strong> ${event.type === event.reason ? '' : esc(event.reason)}</div></article>`));
  }

  function taskCard(task, name) {
    return panel(`<div class="between"><strong>${esc(name)}</strong>
      <div class="row">${badge(task.stage)} ${badge(task.state)}</div></div>
      <h3>${esc(task.action)}</h3>
      <div>${esc(officer(task.ownerAssignmentId))}${task.recipientId ? ' → ' + esc(officer(task.recipientId)) : ''}</div>
      <div class="between"><span class="${task.late ? 'danger' : 'muted'}">
        ${task.late ? t('Overdue', 'தாமதம்') : t('Due', 'கெடு')} · ${task.dueAt ? date(task.dueAt) : '—'}</span>
        ${link('task', task.id, t('Open task', 'பணியைக் காண்க'))}</div>`);
  }

  async function inbox() {
    const overdue = id === 'overdue';
    const workId = overdue ? '' : id;
    const [tasks, works, events] = await Promise.all([
      all(workId ? 'works/' + workId + '/tasks' : overdue ? 'tasks?late=true' : 'tasks'),
      workId ? get('works/' + workId).then(work => [work]) : all('works'),
      workId ? all('works/' + workId + '/history') : []
    ]);
    const titles = new Map(works.map(work => [work.id, work.code + ' · ' + work.name]));
    const stage = select('stage', t('Stage', 'நிலை'), [
      ['all', t('All stages', 'அனைத்து நிலைகள்')],
      ...Array.from(new Set(tasks.map(row => row.stage)), code => [code, label(code)])]);
    const age = select('age', t('Time in stage', 'நிலையில் உள்ள காலம்'), [
      ['all', t('Any age', 'எல்லா நாட்களும்')], ['0', t('0–2 days', '0–2 நாட்கள்')],
      ['3', t('3–6 days', '3–6 நாட்கள்')], ['7', t('7+ days', '7+ நாட்கள்')]]);
    const view = select('view', t('Show', 'காண்பி'), [
      ['all', t('All tasks', 'அனைத்தும்')], ['mine', t('Assigned to me', 'எனக்கு ஒதுக்கியவை')],
      ['late', t('Overdue', 'தாமதம்')], ['held', t('Held', 'நிறுத்தம்')],
      ['in_transit', t('In transit', 'அனுப்பப்பட்டது')]]);
    const filters = form(`<div class="grid">${view + stage + age}</div>`, (data, element) => {
      const {view, stage, age} = Object.fromEntries(data);
      const list = element.closest('[data-inbox]');
      let count = 0;
      for (const [i, task] of tasks.entries()) {
        const days = Math.floor(task.elapsedSeconds / 86400);
        const group = days < 3 ? '0' : days < 7 ? '3' : '7';
        const matches = view === 'all' || view === task.state || (view === 'late' && task.late)
          || (view === 'mine' && (mine(task.ownerAssignmentId) || mine(task.recipientId)));
        const visible = matches && (stage === 'all' || task.stage === stage) && (age === 'all' || age === group);
        list.querySelector('[data-index="' + i + '"]').hidden = !visible;
        if (visible) count++;
      }
      list.querySelector('output').textContent = count;
    }, t('Apply filters', 'வடிகட்டு'));
    const follow = workId && can('assign') ? command(t('Assign follow-up', 'தொடர் பணி ஒதுக்கு'),
      destination() + time('dueAt', t('Due by', 'கெடு')) + notes,
      'tasks/follow-ups', undefined, values => ({...values, workId, dueAt: iso(values.dueAt)}),
      result => go('task', result.id)) : '';
    return (workId ? workHeading(works[0]) : '') + follow +
      (overdue ? `<div class="between"><h2>${t('Overdue tasks','தாமதமான பணிகள்')}</h2>${link('tasks', '', t('All tasks','அனைத்து பணிகள்'))}</div>` : '') +
      `<div class="stack" data-inbox>${panel(filters)}
        <h2>${t('Tasks', 'பணிகள்')} · <output>${tasks.length}</output></h2>
        ${tasks.map((task, i) => `<div data-index="${i}">${taskCard(task, titles.get(task.workId))}</div>`).join('') || empty()}
      </div>` + (workId ? history(events) : '');
  }

  function custody(task) {
    if (task.state === 'resolved' || task.state === 'cancelled') return '';
    const owns = mine(task.ownerAssignmentId);
    const open = task.state === 'open' && owns;
    const peers = officers.filter(p => p.role === task.ownerRole && p.id !== task.ownerAssignmentId);
    const buttons = [];
    function add(verb, title, fields, toBody = values => values) {
      buttons.push(command(title, fields, 'tasks/' + task.id + '/' + verb, task.version, toBody));
    }
    function annotated(verb, title) {
      add(verb, title, notes, values => ({...values, reasonCode: verb}));
    }
    if (can('act')) {
      annotated('notes', t('Add note', 'குறிப்பு சேர்'));
      if (open && task.localTask) annotated('resolve', t('Close follow-up', 'தொடர் பணியை முடி'));
      if (operational && open) {
        add('hold', t('Place on hold', 'நிறுத்தி வை'), field('reasonCode', t('Reason code', 'காரணக் குறியீடு'))
          + notes + time('reviewAt', t('Review on', 'மீளாய்வு தேதி')), v => ({...v, reviewAt: iso(v.reviewAt)}));
        if (peers.length) add('dispatch', t('Dispatch', 'அனுப்பு'), destination(peers, 'destinationAssignmentId') + reason);
      }
      if (operational && owns && task.state === 'held') annotated('resume', t('Resume task', 'மீண்டும் தொடங்கு'));
    }
    if (operational && can('receive') && task.state === 'in_transit' && mine(task.recipientId)) {
      annotated('acknowledge', t('Accept custody', 'பொறுப்பை ஏற்கவும்'));
    }
    if (operational && can('assign') && peers.length) {
      add('transfer', t('Transfer custody', 'பொறுப்பை மாற்று'), destination(peers) +
        field('orderRef', t('Order reference', 'ஆணை எண்')) + reason);
    }
    if (can('notify')) annotated('reminders', t('Send reminder', 'நினைவூட்டு'));
    if (can('refer')) add('escalations', t('Escalate', 'மேலதிகாரிக்கு அனுப்பு'), destination() +
      field('reasonCode', t('Reason code', 'காரணக் குறியீடு')) + notes);
    return buttons.join('');
  }

  async function taskDetail() {
    const task = await get('tasks/' + id);
    const [work, events] = await Promise.all([get('works/' + task.workId), all('works/' + task.workId + '/history')]);
    const nav = [link('tasks', work.id, t('Work history', 'பணி வரலாறு'))];
    if (task.claimId) nav.push(link('claim', task.claimId, t('Review claim', 'பட்டியலைப் பார்'), 'button'));
    else if (task.stage === 'draft') nav.push(link('claims', work.id, t('Claims', 'பட்டியல்கள்')));
    if (['measure', 'check'].includes(task.stage)) nav.push(link('measurements', work.id, t('Measurements', 'அளவீடுகள்')));
    if (task.stage === 'quality') nav.push(link('evidence', work.id, t('Evidence', 'சான்றுகள்')));
    return workHeading(work) + panel(`<div class="row">${badge(task.stage)} ${badge(task.state)}</div>
      <h2>${esc(task.action)}</h2><p>${esc(officer(task.ownerAssignmentId))}
      ${task.recipientId ? ' → ' + esc(officer(task.recipientId)) : ''}</p>
      ${note(t('Entered', 'தொடங்கியது') + ' · ' + date(task.enteredAt))}
      ${task.dueAt ? note(t('Due', 'கெடு') + ' · ' + date(task.dueAt)) : ''}
      <div class="row">${nav.join('')}</div>`) + custody(task) + history(events.filter(e => e.entityId === id));
  }

  async function alerts() {
    const rows = await all('alerts');
    const active = rows.filter(a => !['resolved', 'suppressed'].includes(a.status));
    return cards(active, alert => {
      const base = 'alerts/' + alert.id;
      let buttons = '';
      if (mine(alert.recipientAssignmentId)) {
        if (can('receive') && alert.status !== 'acknowledged') {
          buttons += command(t('Acknowledge alert', 'பெற்றதை உறுதி செய்'), notes +
            time('expectedResolution', t('Expected resolution', 'எதிர்பார்க்கும் தீர்வு தேதி')),
            base + '/acknowledge', alert.version, v => ({...v, expectedResolution: iso(v.expectedResolution)}));
        }
        if (can('refer')) buttons += command(t('Resolve alert', 'எச்சரிக்கையை முடி'),
          notes, base + '/resolve', alert.version, v => ({...v, reasonCode: 'resolved'}));
      }
      return panel(`<div class="between">${badge(alert.status)}
        <span>${t('Tier', 'அடுக்கு')} ${esc(alert.tier)}</span></div>
        <h3>${esc(alert.reason)}</h3>
        ${note(officer(alert.recipientAssignmentId) + ' · ' + date(alert.dueAt))}
        ${alert.expectedResolution ? note(t('Expected resolution', 'எதிர்பார்க்கும் தீர்வு தேதி') + ' · ' + date(alert.expectedResolution)) : ''}
        ${link('task', alert.taskId, t('Open task', 'பணியைக் காண்க'))}${buttons}`);
    });
  }


  async function claims() {
    const [rows, works] = await Promise.all([
      all(id ? 'works/' + id + '/claims' : 'claims'),
      id ? get('works/' + id).then(work => [work]) : all('works')
    ]);
    const titles = new Map(works.map(work => [work.id, work.code + ' · ' + work.name]));
    let create = '';
    if (operational && can('prepare')) {
      if (!id) create = link('works', '', t('Choose a work to bill', 'பட்டியலுக்கு பணியைத் தேர்வு செய்க'));
      else {
        const [dec] = await all('works/' + id + '/eligibility');
        if (dec.state === 'eligible_unbilled') {
          const evidence = await all('works/' + id + '/evidence');
          const line = dec.lines[0];
          create = command(t('Reserve draft', 'வரைவு ஒதுக்கு'),
            note(label(dec.billType) + ' · ' + line.freeQty + ' ' + line.unit + ' × ' + money(line.ratePaise)) +
            field('payeeRef', t('Payee reference', 'பெறுநர் குறிப்பு')) +
            field('qty', t('Quantity', 'அளவு') + ' (' + line.unit + ')', 'text',
              `inputmode="decimal" value="${esc(line.freeQty)}" ${dec.billType === 'final' ? 'readonly' : ''}`) +
            proof(evidence, false), 'claims', undefined,
            (v, data) => ({decisionIds: [dec.id], billType: dec.billType, payeeRef: v.payeeRef,
              lines: [{lotId: line.lotId, qty: v.qty}], evidenceIds: evidenceIds(data)}),
            result => go('claim', result.id));
        } else create = panel(badge(dec.state) + note(dec.nextAction));
      }
    }
    return (id ? workHeading(works[0]) : '') + create + cards(rows, claim =>
      panel(`<div class="between"><strong>${esc(titles.get(claim.workIds[0]))}</strong>${badge(claim.phase)}</div>
        <div>${esc(claim.payeeRef)} · ${esc(label(claim.billType))} · ${esc(claim.id.slice(0, 8))}</div>
        <div class="between"><h3>${money(claim.grossPaise)}</h3>
        ${link('claim', claim.id, t('Review claim', 'பட்டியலைப் பார்'))}</div>`));
  }

  function claimCommands(claim, task, evidence) {
    if (!operational || !task || task.state !== 'open' || !mine(task.ownerAssignmentId)) return '';
    const claimPath = 'claims/' + claim.id + '/';
    const taskPath = 'tasks/' + task.id + '/';
    const proofFields = proof(evidence, true, claim.evidenceIds);
    const needsProof = proofNeeded(task.workId);
    const reasonAction = (verb, title) => command(title, notes, claimPath + verb, claim.version,
      v => ({...v, reasonCode: verb}));
    if (can('prepare') && (task.stage === 'draft' || task.stage === 'fix')) {
      return (task.stage === 'draft'
        ? reasonAction('submit', t('Submit claim', 'பட்டியலை சமர்ப்பி'))
        : command(t('Revise claim', 'பட்டியலை திருத்து'),
          note(t('Keep the same payee and quantity. Select the supporting documents for this revision.',
            'பெறுநரும் அளவும் மாறாது. திருத்தத்திற்கான சான்றுகளைத் தேர்வு செய்க.')) +
          proof(evidence, false, claim.evidenceIds), claimPath + 'revise', claim.version,
          async (_, data) => {
            const [dec] = await all('works/' + task.workId + '/eligibility');
            return {decisionIds: [dec.id], billType: claim.billType, payeeRef: claim.payeeRef,
              lines: claim.lines, evidenceIds: evidenceIds(data)};
          })) + reasonAction('cancel', t('Cancel claim', 'பட்டியலை ரத்து செய்'));
    }
    if (task.stage === 'inspection' && can('inspect')) {
      if (!proofFields) return needsProof;
      return command(t('Record inspection', 'ஆய்வைப் பதிவு செய்'),
        decision + time('visitAt', t('Visit time', 'ஆய்வு நேரம்')) +
        field('remarks', t('Findings', 'கண்டறிந்தவை')) + proofFields,
        taskPath + 'inspect', task.version, (v, data) => ({
          accepted: v.accept === 'yes', visitAt: iso(v.visitAt), remarks: v.remarks,
          evidenceIds: evidenceIds(data)}));
    }
    if (task.stage === 'review' && can('scrutinise')) {
      return (proofFields ? command(t('Complete scrutiny', 'சரிபார்ப்பை முடி'), proofFields,
        taskPath + 'scrutinise', task.version, (_, data) => ({
          revision: claim.revision, evidenceIds: evidenceIds(data)})) : needsProof) +
        command(t('Return for correction', 'திருத்தத்திற்கு அனுப்பு'),
          field('field', t('Field to correct', 'திருத்த வேண்டிய புலம்')) + reason,
          taskPath + 'return', task.version, v => ({revision: claim.revision, defects: [v]}));
    }
    if (task.stage === 'approve' && can('approve')) {
      return (proofFields ? command(t('Approve claim', 'பட்டியலை அங்கீகரி'), reason + proofFields,
        claimPath + 'approve', claim.version, (v, data) => ({
          taskId: task.id, reason: v.reason, evidenceIds: evidenceIds(data)})) : needsProof) +
        reasonAction('reject', t('Reject claim', 'பட்டியலை நிராகரி'));
    }
    return '';
  }

  async function claimDetail() {
    const claim = await get('claims/' + id);
    const workId = claim.workIds[0];
    const [work, tasks, evidence, events] = await Promise.all([
      get('works/' + workId), all('tasks?claimId=' + id), all('works/' + workId + '/evidence'),
      all('claims/' + id + '/history')
    ]);
    const task = tasks[0];
    const attached = evidence.filter(row => claim.evidenceIds.includes(row.id));
    const summary = panel(`<div class="between"><h2>${esc(claim.payeeRef)}</h2>${badge(claim.phase)}</div>
      <strong class="metric">${money(claim.grossPaise)}</strong>
      <div>${esc(label(claim.billType))} · ${t('Revision', 'திருத்தம்')} ${esc(claim.revision)} ·
        ${t('Quantity', 'அளவு')} ${esc(claim.lines.map(line => line.qty).join(', '))} · ${badge(claim.reservationState)}</div>
      ${note(claim.number || claim.id)}
      ${attached.map(row => note(row.kind + ' · ' + row.id.slice(0, 8) + ' · ' + label(row.state))).join('')}
      <div class="row">${link('evidence', workId, t('Evidence', 'சான்றுகள்'))}
        ${link('claims', workId, t('Other claims', 'பிற பட்டியல்கள்'))}
        ${can('finance') && claim.phase === 'approved' ? link('finance', '', t('Payments', 'கொடுப்பனவுகள்')) : ''}</div>`);
    return workHeading(work) + summary + (task ? taskCard(task, label(task.stage)) : '') +
      claimCommands(claim, task, evidence) + history(events);
  }

  function evidenceUpload(rows) {
    if (!operational || !can('evidence') || !can('upload')) return '';
    const uploads = new WeakMap();
    const rejected = rows.filter(row => row.state === 'rejected');
    const replacement = rejected.length ? select('replace', t('Replace rejected evidence', 'நிராகரித்த சான்றை மாற்று'), [
      ['new', t('New document', 'புதிய ஆவணம்')],
      ...rejected.map(row => [row.id, row.kind + ' · ' + row.id.slice(0, 8)])
    ]) : '';
    return command(t('Upload evidence', 'சான்றை பதிவேற்று'), replacement +
      field('kind', t('Document type', 'ஆவண வகை')) +
      field('file', t('PDF, JPEG or PNG up to 8 MB', 'PDF, JPEG அல்லது PNG, அதிகபட்சம் 8 MB'),
        'file', 'accept="application/pdf,image/jpeg,image/png"'),
      'evidence', undefined, async ({kind, replace, file}) => {
        const previous = rejected.find(row => row.id === replace);
        if (previous && previous.kind !== kind) throw Error(t('Use the same document type.', 'அதே ஆவண வகையைப் பயன்படுத்தவும்.'));
        if (!uploads.has(file)) {
          uploads.set(file, await ctx.upload(file, {kind: 'evidence', workId: id}));
        }
        const artifact = uploads.get(file);
        return {workId: id, artifactId: artifact.id, kind, supersedesId: previous?.id};
      });
  }

  async function download(row) {
    const bytes = await get('artifacts/' + row.artifactId + '/content');
    const url = URL.createObjectURL(new Blob([bytes], {type: 'application/octet-stream'}));
    const anchor = document.createElement('a');
    anchor.href = url;
    const signature = new Uint8Array(bytes)[0];
    const extension = signature === 0x25 ? 'pdf' : signature === 0x89 ? 'png' : 'jpg';
    anchor.download = 'evidence-' + row.id + '.' + extension;
    anchor.click();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
  }

  async function documents() {
    const [work, rows, quality] = await Promise.all([get('works/' + id), all('works/' + id + '/evidence'),
      can('notify') ? all('tasks?workId=' + id + '&stage=quality') : []]);
    const request = quality.length ? command(t('Request QC report', 'தர அறிக்கை கோரு'),
      field('reportRef', t('Report reference', 'அறிக்கை எண்')) + field('message', t('Message', 'செய்தி')),
      'evidence/requests', undefined, v => ({items: [{workId: id, reportRef: v.reportRef}], message: v.message})) : '';
    return workHeading(work) + evidenceUpload(rows) + request + cards(rows, row => {
      const review = operational && can('qc') && row.state === 'pending' ?
        command(t('Review evidence', 'சான்றை மதிப்பிடு'), decision + reason,
          'evidence/' + row.id + '/review', row.version, v => ({accept: v.accept === 'yes', reason: v.reason})) : '';
      return panel(`<div class="between"><h3>${esc(row.kind)}</h3>${badge(row.state)}</div>
        ${note(row.id.slice(0, 8) + ' · ' + t('Revision', 'திருத்தம்') + ' ' + row.revision)}
        ${row.reason ? note(row.reason) : ''}
        ${can('download') ? action(t('Download', 'பதிவிறக்கு'), () => download(row), 'button secondary') : ''}
        ${review}`);
    });
  }

  async function measurements() {
    const [work, entries, agreements, evidence] = await Promise.all([
      get('works/' + id), all('works/' + id + '/measurements'),
      all('works/' + id + '/agreements'), all('works/' + id + '/evidence')
    ]);
    const items = agreements.flatMap(a => a.items);
    const proofFields = proof(evidence);
    const needsEvidence = operational && !proofFields && (can('measure') || can('check'));
    let record = '';
    if (operational && can('measure') && proofFields && items.length) {
      record = command(t('Record measurement', 'அளவைப் பதிவு செய்'),
        select('itemId', t('Item and sanctioned quantity', 'இனம் மற்றும் அனுமதித்த அளவு'),
          items.map(item => [item.itemId, item.code + ' · ' + item.capQty + ' ' + item.unit])) +
        field('bookRef', t('Measurement book', 'அளவுப் புத்தகம்')) +
        field('page', t('Page', 'பக்கம்')) +
        field('toQty', t('Cumulative quantity', 'மொத்த அளவு'), 'text', 'inputmode="decimal"') +
        time('measuredAt', t('Measured on', 'அளவிட்ட தேதி')) + proofFields,
        'measurements', undefined, (v, data) => ({
          workId: id, itemId: v.itemId, bookRef: v.bookRef, page: v.page,
          fromQty: '0', toQty: v.toQty, unit: items.find(item => item.itemId === v.itemId).unit,
          measuredAt: iso(v.measuredAt), evidenceIds: evidenceIds(data)}));
    }
    return workHeading(work) + link('evidence', id, t('Evidence', 'சான்றுகள்')) +
      (needsEvidence ? proofNeeded(id) : record) + cards(entries, row => {
        const entry = row.entry;
        const recheck = row.state !== 'pending' && !row.currentVerification;
        const check = operational && can('check') && proofFields && !row.currentVerification ?
          command(t('Check measurement', 'அளவைச் சரிபார்'),
            decision + reason + proof(evidence, true, entry.evidenceIds), 'measurements/' + row.id + '/check',
            row.version, (v, data) => ({accept: v.accept === 'yes', reason: v.reason, evidenceIds: evidenceIds(data)})) : '';
        return panel(`<div class="between"><h3>${esc(entry.bookRef)} · ${esc(entry.page)}</h3>${badge(row.state)}</div>
          <strong>${esc(entry.fromQty)} – ${esc(entry.toQty)} ${esc(entry.unit)}</strong>
          ${note(date(entry.measuredAt) + ' · ' + entry.evidenceIds.map(key => key.slice(0, 8)).join(', '))}
          ${recheck ? note(t('No current verification', 'தற்போதைய சரிபார்ப்பு இல்லை')) : ''}${check}`);
      });
  }

  return {tasks: inbox, task: taskDetail, claims, claim: claimDetail, alerts, evidence: documents, measurements}[route]();
}
