// District tools share the signed-in session, route lifetime and retry handling of the shell.
export async function render(ctx) {
  const { t, esc, can, me, route } = ctx;
  const test = me.mode === 'test';
  const screen = {
    finance: (can('finance') || (test && can('test'))) && finance,
    planning: can('plan') && planning,
    reports: (can('audit') || can('export')) && reports,
    admin: can('admin_read') && admin
  }[route];
  if (!screen) return `<p class="warning">${t('Permission required', 'அனுமதி தேவை')}</p>`;

  function input(name, title, type = 'text', attributes = 'required maxlength="500"') {
    return `<label>${title}<input name="${name}" type="${type}" ${attributes}></label>`;
  }
  function select(name, title, options, required = true) {
    return `<label>${title}<select name="${name}" ${required ? 'required' : ''}>
      ${options.map(([id, caption]) => `<option value="${esc(String(id))}">${esc(String(caption))}</option>`).join('')}
    </select></label>`;
  }
  function check(name, id, caption, checked = false) {
    return `<label class="row"><input type="checkbox" style="width:auto" name="${name}"
      value="${esc(String(id))}" ${checked ? 'checked' : ''}>${esc(caption)}</label>`;
  }
  const panel = (title, content) => `<section class="panel stack"><h2>${title}</h2>${content}</section>`;
  const empty = `<p class="muted">${t('No records', 'பதிவுகள் இல்லை')}</p>`;
  return screen({ ...ctx, test, input, select, check, panel, empty });
}

function saveFile(bytes, name) {
  const url = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }));
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = name;
  anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}

// Accept decimal rupees only at the form boundary. No floating-point multiplication.
function paise(value) {
  const [whole, fraction = ''] = value.split('.');
  return Number(whole + fraction.padEnd(2, '0'));
}
const rupeeInput = 'required inputmode="decimal" pattern="[0-9]{1,13}([.][0-9]{1,2})?"';
const splitList = value => value.split(',').map(item => item.trim()).filter(Boolean);
const toIST = local => new Date(local + ':00+05:30').toISOString();
const short = id => id.slice(0, 8);

async function finance(ctx) {
  const { id, all, t, esc, label, money, can, link, panel, empty } = ctx;
  const [claims, works] = await Promise.all([all('claims?state=approved'), all('works')]);
  const names = new Map(works.map(work => [work.id, work.code]));
  const title = claim => `${names.get(claim.workIds[0])} · ${claim.payeeRef} · ${short(claim.id)}`;
  const selected = claims.find(claim => claim.id === id);
  if (selected) {
    const back = link('finance', '', t('All settlements', 'அனைத்துக் கணக்குகள்'));
    return `<div class="between">${back}${link('claim', id, t('View claim', 'பட்டியலை காண்க'))}</div>
      <h2>${esc(title(selected))}</h2>
      ${can('finance') ? await settlement(ctx, selected) : ''}
      ${ctx.test && can('test') ? syntheticEvents(ctx, selected) : ''}`;
  }
  const payments = can('finance') ? await all('payments') : [];
  const balances = new Map(payments.map(item => [item.claimId, item]));
  const summary = payments.length ? `<div class="grid">${[
    [t('Approved net', 'அங்கீகரித்த நிகரம்'), 'netPaise'],
    [t('Outstanding', 'நிலுவை'), 'outstandingPaise'],
    [t('Reversed', 'திரும்பப் பெற்றது'), 'reversedPaise']
  ].map(([caption, key]) => panel(caption, `<div class="metric">${money(payments.reduce((sum, row) => sum + row[key], 0))}</div>`)).join('')}</div>` : '';
  const rows = claims.map(claim => {
    const balance = balances.get(claim.id);
    return `<div class="between">
      ${link('finance', claim.id, title(claim))}
      <span>${balance ? esc(label(balance.state)) + ' · ' + money(balance.outstandingPaise) : money(claim.netPaise)}</span>
    </div>`;
  }).join('');
  return summary + panel(can('finance') ? t('Claims & balances', 'பட்டியல்களும் நிலுவையும்')
    : t('Approved claims · test events', 'அங்கீகரித்த பட்டியல்கள் · சோதனை நிகழ்வுகள்'), rows || empty);
}

async function settlement(ctx, claim) {
  const { all, can, date, empty, esc, form, get, input, label, link, money, panel, refresh, select, t, write } = ctx;
  const base = `claims/${claim.id}`;
  const [balance, receipt, transactions] = await Promise.all([
    get(base + '/settlement'), get(base + '/receipt'), all(base + '/transactions')
  ]);
  const fields = [
    [t('Net amount', 'நிகரத் தொகை'), balance.netPaise],
    [t('Confirmed credits', 'உறுதியான வரவுகள்'), balance.confirmedPaise],
    [t('Reversed', 'திரும்பப் பெற்றது'), balance.reversedPaise],
    [t('Outstanding', 'நிலுவை'), balance.outstandingPaise],
    [t('Excess', 'கூடுதல்'), balance.excessPaise]
  ];
  let html = panel(esc(label(balance.state)), fields.map(([title, value]) =>
    `<div class="between"><span>${title}</span><strong>${money(value)}</strong></div>`).join('') +
    `<details><summary>${t('View local statement', 'உள்ளூர் அறிக்கை')}</summary>
      <p>${esc(receipt.number)} · ${esc(date(receipt.asOf))}</p>
      <p>${t('Net received', 'பெற்ற நிகரம்')} ${money(receipt.confirmedNetPaise)} ·
      ${t('Balance', 'நிலுவை')} ${money(receipt.balancePaise)}</p>
    </details>`);
  html += panel(t('Matched transactions', 'பொருத்திய பரிவர்த்தனைகள்'), transactions.map(event =>
    `<div><div class="between"><b>${esc(event.externalRef)}</b>
      <span>${esc(label(event.kind))} · ${money(event.allocatedPaise ?? event.amountPaise)}</span></div>
      <small>${esc(date(event.at))} · ${esc(event.id)}</small></div>`).join('') || empty);

  if (!can('reconcile')) return html;
  const [unmatched, evidence] = await Promise.all([all('payments/unmatched'), all(`works/${claim.workIds[0]}/evidence`)]);
  const matched = new Set(transactions.map(item => item.id));
  const available = unmatched.filter(event => !matched.has(event.id) &&
    (event.kind === 'credit' || (event.kind === 'reversal' && matched.has(event.originalId))));
  const accepted = evidence.filter(item => item.state === 'accepted');
  let match = empty;
  if (available.length && !accepted.length) {
    match = link('evidence', claim.workIds[0], t('Accepted evidence required', 'ஏற்றுக்கொண்ட சான்று தேவை'));
  } else if (available.length) {
    match = form(
      select('eventId', t('Event · unallocated', 'நிகழ்வு · ஒதுக்காத தொகை'), available.map(item =>
        [item.id, `${label(item.kind)} · ${item.externalRef} · ${money(item.remainingPaise ?? item.amountPaise)}`])) +
      input('amount', t('Match amount (₹)', 'பொருத்தும் தொகை (₹)'), 'text', rupeeInput) +
      select('evidenceId', t('Accepted proof', 'ஏற்றுக்கொண்ட சான்று'), accepted.map(item =>
        [item.id, `${label(item.kind)} · ${short(item.id)}`])) +
      input('reason', t('Reason', 'காரணம்')), async data => {
        const amountPaise = paise(data.get('amount'));
        const event = available.find(item => item.id === data.get('eventId'));
        if (!amountPaise || amountPaise > (event.remainingPaise ?? event.amountPaise)) {
          throw Error(t('Check the available amount', 'கிடைக்கும் தொகையைச் சரிபார்க்கவும்'));
        }
        await write(`payments/${balance.id}/matches`, {
          amountPaise, eventId: event.id, evidenceId: data.get('evidenceId'), reason: data.get('reason')
        }, balance.version);
        await refresh();
      }, t('Confirm match', 'பொருத்தத்தை உறுதிப்படுத்து'));
  }
  return html + panel(t('Match a vendor event', 'விற்பனையாளர் நிகழ்வைப் பொருத்து'), match);
}

function syntheticEvents(ctx, claim) {
  const { input, form, panel, t, write } = ctx;
  function eventForm(kind) {
    const reversal = kind === 'reversal';
    return form(input('reference', t('Ledger reference', 'பதிவேட்டு குறிப்பு'), 'text', 'required maxlength="100"') +
      input('amount', t('Amount (₹)', 'தொகை (₹)'), 'text', rupeeInput) +
      (reversal ? input('originalId', t('Original credit ID', 'முதல் வரவு அடையாளம்')) : '') +
      '<output aria-live="polite"></output>', async (data, element) => {
      const body = { claimId: claim.id, kind, amountPaise: paise(data.get('amount')), reference: data.get('reference') };
      if (reversal) body.originalId = data.get('originalId').trim();
      const job = await write('test/events', body);
      element.reset();
      element.querySelector('output').textContent = t('Event ID', 'நிகழ்வு அடையாளம்') + ' · ' + job.resourceIds[0];
    }, reversal ? t('Record reversal', 'திரும்பப் பெற்றதை பதிவு செய்') : t('Record credit', 'வரவைப் பதிவு செய்'));
  }
  return panel(t('Test ledger', 'சோதனைப் பதிவேடு'),
    `<p class="muted">${t('Keep the event ID for a reversal. Accounts must match each event separately.',
      'திரும்பப் பெற நிகழ்வு அடையாளத்தைச் சேமிக்கவும். கணக்காளர் ஒவ்வொரு நிகழ்வையும் தனியே பொருத்த வேண்டும்.')}</p>
    <div class="grid">${eventForm('credit')}${eventForm('reversal')}</div>`);
}

async function planning(ctx) {
  const { all, catalog, check, empty, form, go, id, input, label, panel, select, t, write } = ctx;
  const works = await all('works');
  const codes = new Map(works.map(work => [work.id, work.code]));
  const name = workId => codes.get(workId) || short(workId);
  const route = /^(visits|interventions)-([a-f0-9-]{36})$/.exec(id);
  if (route) return planResult(ctx, route[1], route[2], name);
  const tasks = await all('tasks');
  if (!tasks.length) return empty;
  const choices = list => list.map(task => check('taskIds', task.id,
    `${name(task.workId)} · ${label(task.stage)} · ${task.action}`)).join('');
  function chosen(data, max) {
    const ids = data.getAll('taskIds');
    if (!ids.length || ids.length > max) {
      throw Error(t(`Select 1–${max} tasks`, `1–${max} பணிகளைத் தேர்ந்தெடுங்கள்`));
    }
    return ids;
  }

  const eligible = tasks.filter(item => item.state === 'open' && ['check', 'inspection'].includes(item.stage));
  const owners = [...new Set(eligible.map(task => task.ownerAssignmentId))];
  const visits = owners.length ? form(
    choices(eligible) +
    select('owner', t('Assigned officer', 'பொறுப்பு அலுவலர்'), owners.map(owner => {
      const assignment = catalog.assignments?.find(item => item.id === owner);
      return [owner, assignment?.displayName || short(owner)];
    })) + input('depot', t('Departure point', 'புறப்படும் இடம்')) +
    input('start', t('Start (IST)', 'தொடக்கம் (IST)'), 'datetime-local') +
    input('end', t('Return by (IST)', 'திரும்பும் நேரம் (IST)'), 'datetime-local'), async data => {
      const plan = await write('visits/preview', {
        taskIds: chosen(data, 100), assignmentIds: [data.get('owner')], depotRef: data.get('depot'),
        availability: { start: toIST(data.get('start')), end: toIST(data.get('end')) },
        unavailableWorkIds: [], hypotheticalReportIds: []
      });
      go('planning', 'visits-' + plan.id);
    }, t('Preview route', 'வழித்தட முன்னோட்டம்')) : t('No open checks or inspections', 'திறந்த ஆய்வுப் பணிகள் இல்லை');

  const blockers = ['measurement_pending', 'verification_pending', 'evidence_missing', 'not_due'];
  const interventions = form(choices(tasks) +
    `<h3>${t('Assume these blockers clear', 'இந்தத் தடைகள் நீங்கினால்')}</h3>` +
    blockers.map(code => check('codes', code, label(code))).join('') +
    select('hours', t('Horizon (hours)', 'கால அளவு (மணி)'), [[24, 24], [48, 48], [72, 72]]),
    async data => {
      const scenario = await write('interventions/preview', {
        taskIds: chosen(data, 500), horizonHours: Number(data.get('hours')), resolveBlockerCodes: data.getAll('codes')
      });
      go('planning', 'interventions-' + scenario.id);
    }, t('Estimate impact', 'தாக்கத்தைக் கணக்கிடு'));
  return `<div class="grid">${panel(t('Visit planner', 'கள ஆய்வுத் திட்டம்'), visits)}
    ${panel(t('Intervention scenario', 'தலையீட்டுக் கணிப்பு'), interventions)}</div>`;
}

async function planResult(ctx, kind, id, name) {
  const { date, esc, form, get, input, link, money, panel, refresh, t, write } = ctx;
  const path = kind + '/' + id;
  const result = await get(path);
  const back = link('planning', '', t('New preview', 'புதிய முன்னோட்டம்'));
  const expires = `<p class="muted">${t('Valid until', 'செல்லுபடியாகும் நேரம்')} ${esc(date(result.expiresAt))}</p>`;
  if (kind === 'interventions') {
    return back + panel(t('Projected impact', 'மதிப்பிடப்பட்ட தாக்கம்'),
      `<div class="metric">${money(result.potentialPaise)}</div>
      <div>${t('Affected works', 'பாதிக்கப்பட்ட பணிகள்')} · ${result.affectedWorkIds.length}</div>
      <div>${t('Late tasks before → after', 'தாமதப் பணிகள் முன் → பின்')} · ${result.baselineLate} → ${result.projectedLate}</div>
      <div class="row">${result.actionableWorkIds.map(work => link('work', work, name(work))).join('')}</div>
      ${result.remaining.map(item => `<div class="warning">${esc(item.reason)}</div>`).join('')}${expires}`);
  }
  const published = result.version > 1;
  const publish = !published && result.solverStatus === 'feasible' && !result.hypothetical && ctx.test;
  return back + panel(published ? t('Visit plan published', 'ஆய்வுத் திட்டம் வெளியிடப்பட்டது') : t('Visit preview', 'ஆய்வு முன்னோட்டம்'),
    result.visits.map(visit => `<div class="between">
      ${link('work', visit.workId, name(visit.workId))}
      <span>${esc(date(visit.arrival))} – ${esc(date(visit.departure))} ·
      ${visit.travelSeconds / 60} ${t('min estimated travel','நிமிட மதிப்பிடப்பட்ட பயணம்')}</span></div>`).join('') +
    result.skipped.map(item => `<div class="warning">${esc(item.action)} · ${esc(item.reason)}</div>`).join('') +
    `<p>${t('Return', 'திரும்புதல்')} · ${esc(date(result.returnAt))}</p>` +
    (published ? '' : expires) + (publish ? form(input('note', t('Visit purpose', 'ஆய்வின் நோக்கம்')), async data => {
      await write(path + '/publish', { reasonCode: 'VISIT', note: data.get('note') }, result.version);
      await refresh();
    }, t('Publish plan', 'திட்டத்தை வெளியிடு')) : ''));
}

async function reports(ctx) {
  const { all, can, date, empty, esc, form, get, input, panel, select, t, write } = ctx;
  let output = '';
  if (can('export') && can('download')) {
    const kinds = [['works', t('Works', 'பணிகள்')]];
    if (can('finance')) kinds.push(['payments', t('Payments', 'பணப்பரிவர்த்தனைகள்')]);
    if (can('audit')) kinds.push(['audit', t('Audit', 'தணிக்கை')]);
    output += panel(t('CSV export', 'CSV பதிவிறக்கம்'), form(select('kind', t('Report', 'அறிக்கை'), kinds) +
      '<output aria-live="polite"></output>', async (data, element) => {
      const kind = data.get('kind');
      const status = element.querySelector('output');
      const job = await write('exports', { kind, format: 'csv', filters: {} });
      for (let i = 0; i < 30; i++) {
        if (!element.isConnected) return;
        const current = await get('jobs/' + job.id);
        status.textContent = ctx.label(current.state);
        if (current.state === 'failed') throw Error(current.errorCode || t('Export failed', 'பதிவிறக்கம் தோல்வி'));
        if (current.state === 'succeeded') {
          const content = await get(`artifacts/${current.resourceIds[0]}/content`);
          if (element.isConnected) saveFile(content, 'kumari-' + kind + '.csv');
          return;
        }
        await new Promise(resolve => setTimeout(resolve, 1000));
      }
      throw Error(t('Export timed out', 'காலக்கெடு முடிந்தது'));
    }, t('Download CSV', 'CSV பதிவிறக்கு')));
  }

  if (can('audit')) {
    const works = await all('works');
    function timeline(events) {
      return events.map(item => `<details><summary>${esc(item.type)} · ${esc(date(item.at))}</summary>
        <p>${esc(item.reason)}</p>
        <div class="small muted">${t('Officer', 'அலுவலர்')} · ${esc(item.actorRef)}</div>
        <div class="small muted">${t('Request', 'கோரிக்கை')} · ${esc(item.requestId)}</div>
      </details>`).join('') || empty;
    }
    const query = select('workId', t('Work', 'பணி'), [['', t('All works', 'அனைத்து பணிகள்')],
      ...works.map(work => [work.id, work.code])], false) +
      input('from', t('From (IST)', 'தொடக்கம் (IST)'), 'datetime-local', '') +
      input('to', t('To (IST)', 'முடிவு (IST)'), 'datetime-local', '');
    const filter = form(`<div class="grid">${query}</div>`, async (data, element) => {
      const params = new URLSearchParams();
      for (const [key, value] of data) {
        if (value) params.set(key, key === 'workId' ? value : toIST(value));
      }
      const events = await all('audit?' + params);
      if (element.isConnected) element.nextElementSibling.innerHTML = timeline(events);
    }, t('Filter events', 'நிகழ்வுகளை வடிகட்டு'));
    output += panel(t('Audit timeline', 'தணிக்கை வரலாறு'),
      `${filter}<div class="stack" aria-live="polite">${timeline(await all('audit'))}</div>`);
  }
  return output;
}

async function admin(ctx) {
  const { id, link, t } = ctx;
  const tabs = [
    ['rules', t('Rules', 'விதிகள்'), rules],
    ['calendars', t('Calendars', 'நாட்காட்டிகள்'), calendars],
    ['assignments', t('Duties', 'பொறுப்புகள்'), assignments]
  ];
  const current = tabs.find(([key]) => key === id) || tabs[0];
  const nav = tabs.map(([key, title]) => link('admin', key, title,
    key === current[0] ? 'button' : 'button secondary')).join('');
  return `<nav class="row">${nav}</nav>${await current[2](ctx)}`;
}

async function assignments(ctx) {
  const { all, catalog, can, check, date, empty, esc, form, input, money, panel, refresh, select, t, test, write } = ctx;
  const duties = await all('assignments');
  const people = new Map(catalog.assignments.map(item => [item.id, item.displayName]));
  const blocks = new Map(catalog.blocks.map(item => [item.id, item.code]));
  const name = duty => `${people.get(duty.id) || short(duty.officerId)} · ${duty.role.toUpperCase()}`;
  const manage = test && can('delegate');
  const rows = duties.map(duty => {
    const scope = [...duty.schemes, ...duty.blockIds.map(id => blocks.get(id) || id)];
    const revoke = manage && duty.acting && !duty.revoked ? form(input('note', t('Reason for revocation', 'ரத்து செய்வதற்கான காரணம்')),
      async data => {
        await write(`assignments/${duty.id}/revoke`, { reasonCode: 'REVOKE', note: data.get('note') }, duty.version);
        await refresh();
      }, t('Revoke duty', 'பொறுப்பை ரத்து செய்')) : '';
    const type = duty.revoked ? t('Revoked', 'ரத்து') : duty.acting ? t('Acting', 'கூடுதல்') : t('Base', 'அடிப்படை');
    return `<details><summary>${esc(name(duty))} · ${type} · ${esc(duty.orderRef)}</summary>
      <p>${esc(date(duty.startsAt))}${duty.endsAt ? ' – ' + esc(date(duty.endsAt)) : ''}</p>
      <p>${esc(scope.join(' · '))} ${duty.limitPaise != null ? money(duty.limitPaise) : ''}</p>
      ${revoke}</details>`;
  }).join('');
  const list = panel(t('Duty register', 'பொறுப்புப் பதிவேடு'), rows || empty);
  if (!manage) return list;
  const base = duties.filter(item => !item.acting && !item.revoked);
  const choices = base.map(item => [item.id, name(item)]);
  const create = form(
    select('base', t('Base duty', 'அடிப்படைப் பொறுப்பு'), choices) +
    input('orderRef', t('Order reference', 'ஆணை எண்')) +
    `<div class="grid">${input('startsAt', t('From (IST)', 'தொடக்கம் (IST)'), 'datetime-local')}
      ${input('endsAt', t('Until (IST)', 'முடிவு (IST)'), 'datetime-local')}</div>
      <details><summary>${t('Narrow the inherited scope', 'தற்போதைய எல்லையைக் குறைக்கவும்')}</summary>
      <h3>${t('Blocks', 'வட்டாரங்கள்')}</h3>${catalog.blocks.map(item => check('blocks', item.id, item.code)).join('')}
      <h3>${t('Schemes', 'திட்டங்கள்')}</h3>${catalog.schemes.map(item => check('schemes', item.code, item.code)).join('')}
      ${input('limit', t('Optional limit (₹)', 'விருப்ப வரம்பு (₹)'), 'text', rupeeInput.replace('required ', ''))}
      </details>`, async data => {
      const duty = base.find(item => item.id === data.get('base'));
      const order = {
        officerId: duty.officerId, role: duty.role, acting: true, orderRef: data.get('orderRef'),
        blockIds: data.getAll('blocks'), schemes: data.getAll('schemes'),
        startsAt: toIST(data.get('startsAt')), endsAt: toIST(data.get('endsAt'))
      };
      if (data.get('limit')) order.limitPaise = paise(data.get('limit'));
      await write('assignments', order);
      await refresh();
    }, t('Record additional duty', 'கூடுதல் பொறுப்பைப் பதிவு செய்'));
  return list + panel(t('Additional charge', 'கூடுதல் பொறுப்பு'), create);
}

async function calendars(ctx) {
  const { all, can, check, empty, esc, form, input, panel, refresh, t, test, write } = ctx;
  const items = await all('calendars');
  const days = t('Mon Tue Wed Thu Fri Sat Sun', 'திங்கள் செவ்வாய் புதன் வியாழன் வெள்ளி சனி ஞாயிறு').split(' ');
  const list = panel(t('Working hours · IST', 'வேலை நேரம் · IST'), items.map(item =>
    `<div><strong>${esc(item.name)} · ${esc(item.orderRef)}</strong>
      <p>${esc(item.opens)} – ${esc(item.closes)} · ${item.weekdays.map(day => days[day - 1]).join(', ')}</p>
      ${item.holidays.length ? esc(item.holidays.join(', ')) : ''}</div>`).join('') || empty);
  if (!test || !can('policy_review')) return list;
  const create = form(
    input('name', t('Calendar name', 'நாட்காட்டியின் பெயர்')) +
    input('orderRef', t('Order reference', 'ஆணை எண்')) +
    `<div class="row">${days.map((day, index) => check('days', index + 1, day, index < 5)).join('')}</div>
    <div class="grid">${input('opens', t('Opens', 'திறப்பு'), 'time')}${input('closes', t('Closes', 'முடிவு'), 'time')}</div>` +
    input('holidays', t('Holidays (YYYY-MM-DD, comma-separated)', 'விடுமுறைகள் (YYYY-MM-DD, காற்புள்ளியால் பிரிக்கவும்)'), 'text', ''),
    async data => {
      await write('calendars', {
        name: data.get('name'), orderRef: data.get('orderRef'), timezone: 'Asia/Kolkata',
        opens: data.get('opens'), closes: data.get('closes'), weekdays: data.getAll('days').map(Number),
        holidays: splitList(data.get('holidays'))
      });
      await refresh();
    }, t('Create calendar', 'நாட்காட்டியை உருவாக்கு'));
  return list + panel(t('New calendar', 'புதிய நாட்காட்டி'), create);
}

async function rules(ctx) {
  const { action, all, can, empty, esc, form, get, input, label, money, panel, refresh, select, t, test, write } = ctx;
  const [items, calendars] = await Promise.all([all('rules'), all('calendars')]);
  const calendarNames = new Map(calendars.map(item => [item.id, item.name]));
  const list = panel(t('Rule register', 'விதிப் பதிவேடு'), items.map(rule => {
    const spec = rule.spec;
    const choices = rule.status === 'draft'
      ? [['publish', t('Publish', 'வெளியிடு')], ['reject', t('Reject', 'நிராகரி')]]
      : rule.status === 'published' ? [['retire', t('Retire', 'முடிவுக்கு கொண்டு வா')]] : [];
    const review = test && can('policy_review') && choices.length ? form(
      select('decision', t('Decision', 'முடிவு'), choices) + input('reason', t('Reason', 'காரணம்')) +
      input('testRunRef', t('Test reference', 'சோதனை குறிப்பு')), async data => {
        await write(`rules/${rule.id}/review`, Object.fromEntries(data), rule.version);
        await refresh();
      }, t('Confirm review', 'மதிப்பாய்வை உறுதிப்படுத்து')) : '';
    const document = can('download') && (can('policy_review') || can('policy')) ? action(
      t('Policy document', 'கொள்கை ஆவணம்'), async () => {
        saveFile(await get(`artifacts/${spec.sourceArtifactId}/content`), `policy-${short(rule.id)}`);
      }, 'button secondary') : '';
    return `<details><summary>${esc(spec.scheme)} · ${esc(label(spec.basis))} · ${esc(label(rule.status))}</summary>
      <p>${esc(spec.effectiveFrom)} – ${esc(spec.effectiveTo || '…')} · ${money(spec.estimateFromPaise)} – ${spec.estimateBelowPaise == null ? '…' : money(spec.estimateBelowPaise)}</p>
      ${spec.milestones.map(item => `<p>${esc(label(item.trigger))} · ${esc(item.value || '')} · § ${esc(item.clauseRef)}</p>`).join('')}
      ${spec.route.map(step => `<p>${esc(label(step.stage))} · ${esc(step.role)} · ${esc(calendarNames.get(step.calendarId))} ·
        ${step.targetMinutes} ${t('min', 'நிமி')}</p>`).join('')}
      ${document}${review}</details>`;
  }).join('') || empty);
  if (!test || !can('policy') || !can('upload')) return list;
  return list + panel(t('Draft a rule', 'விதியை வரைக'), calendars.length ? ruleDraft(ctx, calendars) :
    t('A reviewer must create a calendar first.', 'மதிப்பாய்வாளர் முதலில் ஒரு நாட்காட்டியை உருவாக்க வேண்டும்.'));
}

function ruleDraft(ctx, calendars) {
  const { catalog, form, input, label, refresh, select, t, upload, write } = ctx;
  let previousFile, document;
  const roles = {
    draft: 'prep', fix: 'prep', quality: 'qc', check: 'aee', measure: 'ae', inspection: 'aee',
    review: 'review', approve: 'bdo', change: 'pd', sync: 'data', credit: 'acc', partial: 'acc', reverse: 'acc'
  };
  return form(
    select('scheme', t('Scheme', 'திட்டம்'), catalog.schemes.map(item => [item.code, item.code])) +
    select('basis', t('Basis', 'அடிப்படை'), ['running', 'single', 'milestone'].map(key => [key, label(key)])) +
    `<div class="grid">${input('minimum', t('Estimate from (₹)', 'மதிப்பீடு முதல் (₹)'), 'text', rupeeInput + ' value="0"')}
    ${input('maximum', t('Below (₹, optional)', 'இதற்குக் கீழ் (₹, விருப்பம்)'), 'text', rupeeInput.replace('required ', ''))}
    ${input('start', t('Effective from', 'அமல் தேதி'), 'date')}${input('end', t('Until (optional)', 'முடிவு (விருப்பம்)'), 'date', '')}</div>` +
    input('clause', t('Clause reference', 'விதி எண்')) +
    input('progress', t('Progress in basis points (100 = 1%)', 'முன்னேற்றம் (100 புள்ளி = 1%)'), 'number', 'required min="0" max="10000" step="1"') +
    select('stage', t('Deadline stage', 'காலக்கெடு நிலை'), Object.entries(roles).map(([stage, role]) =>
      [stage, label(stage) + ' · ' + role.toUpperCase()])) +
    select('calendar', t('Calendar', 'நாட்காட்டி'), calendars.map(item => [item.id, item.name])) +
    input('minutes', t('Target working minutes', 'வேலை நேர இலக்கு (நிமிடம்)'), 'number', 'required min="1" max="525600" step="1"') +
    input('source', t('Policy document', 'கொள்கை ஆவணம்'), 'file', 'required accept="application/pdf,image/jpeg,image/png"'),
    async data => {
      const source = data.get('source');
      // Reuse completed uploads when the rule write needs an idempotent retry.
      if (source !== previousFile) {
        document = await upload(source, { kind: 'policy' });
        previousFile = source;
      }
      const basis = data.get('basis');
      const stage = data.get('stage');
      const rule = {
        scheme: data.get('scheme'), basis, billType: basis === 'single' ? 'final' : 'part',
        effectiveFrom: data.get('start'), estimateFromPaise: paise(data.get('minimum')),
        sourceArtifactId: document.id, transitionPolicy: 'pin',
        milestones: [{ trigger: 'progress_bps', value: String(Number(data.get('progress'))), clauseRef: data.get('clause') }],
        route: [{ stage, role: roles[stage], calendarId: data.get('calendar'), targetMinutes: Number(data.get('minutes')),
          requiredEvidence: [], escalateTo: [], thresholdMinutes: [] }]
      };
      if (data.get('end')) rule.effectiveTo = data.get('end');
      if (data.get('maximum')) rule.estimateBelowPaise = paise(data.get('maximum'));
      await write('rules', rule);
      await refresh();
    }, t('Save draft', 'வரைவைச் சேமி'));
}
