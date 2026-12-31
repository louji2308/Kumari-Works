// Administration page: data integration. An administrator (a data operator) drafts input profiles and uploads
// files in any supported format. A different officer with publish authority reviews and publishes. Published
// registers then drive the officer app. Every value shown comes from the API.

const formats = {
  csv: ['csv', 'text/csv'],
  json: ['normalized_json', 'application/json'],
  xml: ['xml', 'application/xml'],
  xlsx: ['xlsx', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet']
}

// Starting point for a profile. Empty sections are valid; the server reports any register field it cannot find.
const profileTemplate = JSON.stringify({
  columns: {},
  ignore: [],
  scale: {progressBps: 'percent', triggerBps: 'percent', estimatePaise: 'rupees', ratePaise: 'rupees'},
  values: {},
  asOf: {format: 'rfc3339'}
}, null, 2)

const profileStates = {
  draft: ['Draft', 'வரைவு'],
  published: ['Published', 'வெளியிடப்பட்டது'],
  rejected: ['Rejected', 'நிராகரிக்கப்பட்டது'],
  retired: ['Retired', 'ஓய்வு பெற்றது']
}

const batchStates = {
  preview: ['Ready for review', 'ஆய்வுக்குத் தயார்'],
  committed: ['Published', 'வெளியிடப்பட்டது'],
  incomplete: ['Missing information', 'தகவல் தேவை'],
  rejected: ['Invalid data', 'தவறான தரவு']
}

const standardProfile = ['standard', 'நிலையான பதிவேடு (kw.csv.v1)']

function stateBadge(ctx, names, state) {
  const { t, esc } = ctx
  return `<span class="badge">${names[state] ? esc(t(...names[state])) : esc(ctx.label(state))}</span>`
}

// Shared with the officer screens: the same bounded polling as the officer data page.
async function waitForJob(ctx, job) {
  const { get, t, toast, refresh } = ctx
  for (let i = 0; i < 20; i++) {
    const status = await get('jobs/' + job.id)
    if (status.state === 'succeeded' || status.state === 'failed') {
      await refresh()
      toast(status.state === 'succeeded'
        ? t('Source refreshed', 'தரவு புதுப்பிக்கப்பட்டது')
        : t('Sync failed. Check the source health below.', 'ஒத்திசைவு தோல்வியடைந்தது. கீழுள்ள தரவு நிலையைச் சரிபார்க்கவும்.'))
      return
    }
    await new Promise(resolve => setTimeout(resolve, 1000))
  }
  toast(t('Still queued. Refresh to check source health.', 'வரிசையில் உள்ளது. நிலையைப் புதுப்பித்துப் பார்க்கவும்.'))
}

function sourceCard(ctx, feed) {
  const { t, esc, date, label, can, action, write, get, refresh } = ctx
  const sync = async () => {
    const job = await write(`sources/${feed.sourceId}/sync`, { kind: 'reconcile' })
    await waitForJob(ctx, job)
  }
  return `<section class="panel stack">
    <div class="between"><h3>${t('Source health', 'தரவு நிலை')} · ${esc(label(feed.source))}</h3>
      <span class="badge">${esc(label(feed.state))}</span></div>
    <p class="small">${t('Last success', 'கடைசியாகப் புதுப்பித்தது')} · ${feed.lastSuccess ? esc(date(feed.lastSuccess)) : '—'}</p>
    <p class="small">${t('Complete through', 'முழுத் தரவு உள்ள நாள்')} · ${feed.completeThrough ? esc(date(feed.completeThrough)) : '—'}</p>
    ${feed.degradedSince ? `<p class="warning">${t('Degraded since', 'இதிலிருந்து தடை')} · ${esc(date(feed.degradedSince))}</p>` : ''}
    ${feed.lastErrorCode ? `<p class="warning">${esc(label(feed.lastErrorCode))}</p>` : ''}
    ${can('ingest') && feed.source === 'register' ? action(t('Sync automated source', 'தானியங்கு மூலத்தை ஒத்திசைக்கவும்'), sync, 'button secondary') : ''}
    <p class="small muted">${t('Sync needs a configured automated source. Uploads are always reviewed first.', 'ஒத்திசைவுக்கு தானியங்கு மூலம் அமைக்கப்பட்டிருக்க வேண்டும். பதிவேற்றங்கள் எப்போதும் முதலில் ஆய்வு செய்யப்படும்.')}</p>
  </section>`
}

function profileRow(ctx, profile) {
  const { t, esc, link, can, me, action, write, refresh, label } = ctx
  const mine = profile.authorId === me.officerId
  const review = decision => async () => {
    await write(`mappings/${profile.id}/review`, { decision }, profile.version)
    await refresh()
  }
  const canReview = profile.state === 'draft' && can('publish') && !mine
  return `<details class="panel" data-profile="${esc(profile.id)}">
    <summary>${esc(profile.code)} · v${esc(profile.profileVersion)} ${stateBadge(ctx, profileStates, profile.state)}</summary>
    <div class="stack">
      <pre class="small"><code>${esc(JSON.stringify(profile.spec, null, 2))}</code></pre>
      ${mine && profile.state === 'draft' ? `<p class="small muted">${t('You drafted this profile. Another officer must publish it.', 'இந்தச் சுயவிவரத்தை நீங்கள் வரைந்தீர்கள். மற்றொரு அலுவலர் வெளியிட வேண்டும்.')}</p>` : ''}
      ${canReview ? `<div class="row">${action(t('Publish profile', 'சுயவிவரத்தை வெளியிடுக'), review('publish'))}${action(t('Reject', 'நிராகரிக்கவும்'), review('reject'), 'button secondary')}</div>` : ''}
    </div>
  </details>`
}

function draftForm(ctx) {
  const { t, form, write, refresh, toast, can } = ctx
  if (!can('ingest')) return ''
  return `<section class="panel stack">
    <h3>${t('Draft an input profile', 'உள்ளீட்டுச் சுயவிவரத்தை வரையவும்')}</h3>
    <p class="muted small">${t('Map a provider’s column names, units, labels and timestamps onto the register fields. Unmapped headers are refused unless listed under ignore.', 'வழங்குநரின் நிரல் பெயர்கள், அலகுகள், குறியீடுகள் மற்றும் நேரத்தைப் பதிவேட்டின் புலங்களுக்கு மாற்றவும். குறிப்பிடப்படாத நிரல்கள் ignore பட்டியலில் இல்லாவிட்டால் ஏற்கப்படாது.')}</p>
    ${form(`<label>${t('Profile code', 'சுயவிவரக் குறியீடு')}<input name="code" pattern="[a-z0-9][a-z0-9-]{1,62}" required></label>
      <label>${t('Profile (JSON)', 'சுயவிவரம் (JSON)')}<textarea name="spec" rows="14" required spellcheck="false">${ctx.esc(profileTemplate)}</textarea></label>`,
      async data => {
        let spec
        try {
          spec = JSON.parse(data.get('spec'))
        } catch {
          throw Error(t('The profile is not valid JSON. Check commas and quotes.', 'சுயவிவரம் சரியான JSON இல்லை. கமா மற்றும் மேற்கோள்குறிகளைச் சரிபார்க்கவும்.'))
        }
        await write('mappings', { code: data.get('code').trim(), spec })
        await refresh()
        toast(t('Draft saved. Another officer must publish it.', 'வரைவு சேமிக்கப்பட்டது. மற்றொரு அலுவலர் வெளியிட வேண்டும்.'))
      }, t('Save draft', 'வரைவைச் சேமிக்கவும்'))}
  </section>`
}

function uploadForm(ctx, source, profiles) {
  const { t, form, upload, write, go, can } = ctx
  if (!(can('ingest') && can('upload'))) return ''
  const options = [`<option value="">${t('Standard register (kw.csv.v1)', 'நிலையான பதிவேடு (kw.csv.v1)')}</option>`,
    ...profiles.map(profile => `<option value="${ctx.esc(profile.id)}">${ctx.esc(profile.code)} · v${ctx.esc(profile.profileVersion)}</option>`)]
  return `<section class="panel stack">
    <h3>${t('Upload a file', 'கோப்பைப் பதிவேற்றவும்')}</h3>
    <p class="muted small">${t('CSV, JSON, XML or Excel up to 8 MiB. Choose an input profile for provider exports with other headers or units.', 'CSV, JSON, XML அல்லது Excel, 8 MiB வரை. வேறு நிரல்கள் அல்லது அலகுகள் உள்ள கோப்புகளுக்கு உள்ளீட்டுச் சுயவிவரத்தைத் தேர்வு செய்க.')}</p>
    ${form(`<label>${t('File', 'கோப்பு')}<input name="file" type="file" accept=".csv,.json,.xml,.xlsx" required></label>
      <label>${t('Input profile', 'உள்ளீட்டுச் சுயவிவரம்')}<select name="profile">${options.join('')}</select></label>`,
      async data => {
        const file = data.get('file')
        const ext = file.name.split('.').pop().toLowerCase()
        if (!Object.hasOwn(formats, ext) || !file.size) {
          throw Error(t('Choose a CSV, JSON, XML or Excel file.', 'CSV, JSON, XML அல்லது Excel கோப்பைத் தேர்வு செய்க.'))
        }
        const [format, mime] = formats[ext]
        const artifact = await upload(file, { kind: 'import', fileName: file.name, mime })
        const profile = data.get('profile')
        const job = await write('imports', {
          sourceId: source.sourceId,
          artifactId: artifact.id,
          mappingVersion: 'kw.csv.v1',
          format,
          ...(profile ? { mappingId: profile } : {})
        })
        go('import/' + job.resourceIds[0])
      }, t('Check file', 'கோப்பைச் சரிபார்'))}
  </section>`
}

const connectorKinds = {
  https_feed: ['Secure web feed (HTTPS)', 'பாதுகாப்பான இணையத் தரவு (HTTPS)'],
  file_drop: ['Watched folder file', 'கண்காணிக்கும் கோப்புறைக் கோப்பு'],
  postgres_view: ['Read-only database view', 'படிக்க மட்டும் தரவுத்தள காட்சி']
}

const connectorErrors = {
  FILE_MISSING: ['The watched file is not in the folder yet', 'கண்காணிக்கும் கோப்புறையில் கோப்பு இன்னும் இல்லை'],
  FILE_TOO_LARGE: ['The file is larger than 8 MiB', 'கோப்பு 8 MiB ஐ விடப் பெரியது'],
  FEED_UNAVAILABLE: ['The source could not be reached. The register stays degraded until a fetch succeeds.', 'தரவு மூலத்தை அடைய முடியவில்லை. வெற்றிகரமாகப் பெறும் வரை பதிவேடு தடைப்பட்டுள்ளது.'],
  INVALID_ENDPOINT: ['The saved address is no longer valid', 'சேமிக்கப்பட்ட முகவரி இனி செல்லுபடியாகாது'],
  NOT_CONFIGURED: ['This connector is not configured on the server', 'இந்த இணைப்பு சேவையகத்தில் அமைக்கப்படவில்லை'],
  NO_PROFILE: ['Its input profile is not published', 'அதன் உள்ளீட்டுச் சுயவிவரம் வெளியிடப்படவில்லை'],
  SOURCE_REJECTED: ['The data was rejected. The register is in conflict until a valid file arrives.', 'தரவு ஏற்கப்படவில்லை. சரியான கோப்பு வரும் வரை பதிவேட்டில் முரண்பாடு உள்ளது.']
}

function connectorRow(ctx, connector) {
  const { t, esc, date, can, action, write, refresh, toast } = ctx
  const kind = connectorKinds[connector.kind]
  const run = async () => {
    await write(`connectors/${connector.id}/run`, {})
    await refresh()
    toast(t('Queued for the next worker pass.', 'அடுத்த பணிச் சுற்றில் இயக்கப்படும்.'))
  }
  const toggle = async () => {
    await write(`connectors/${connector.id}/update`, { enabled: !connector.enabled }, connector.version)
    await refresh()
  }
  const error = connector.lastErrorCode
    ? (connectorErrors[connector.lastErrorCode] ? t(...connectorErrors[connector.lastErrorCode]) : connector.lastErrorCode)
    : ''
  const source = connector.kind === 'postgres_view'
    ? t('Configured database view', 'அமைக்கப்பட்ட தரவுத்தள காட்சி')
    : connector.endpoint || ''
  return `<article class="panel stack" data-connector="${esc(connector.id)}">
    <div class="between"><h3>${esc(connector.name)} · ${kind ? esc(t(...kind)) : esc(connector.kind)}</h3>
      <span class="badge">${connector.enabled ? esc(t('On', 'இயக்கத்தில்')) : esc(t('Off', 'நிறுத்தம்'))}</span></div>
    <p class="small">${esc(t('Source', 'மூலம்'))} · ${esc(source)}</p>
    <p class="small">${esc(t('Every', 'ஒவ்வொரு'))} ${esc(connector.intervalMinutes)} ${esc(t('minutes', 'நிமிடங்களுக்கு ஒருமுறை'))} · ${esc(t('Profile', 'சுயவிவரம்'))} · ${connector.mappingKey ? esc(connector.mappingKey) : esc(t('Standard register (kw.csv.v1)', 'நிலையான பதிவேடு (kw.csv.v1)'))}</p>
    <p class="small">${esc(t('Last attempt', 'கடைசி முயற்சி'))} · ${connector.lastAttemptAt ? esc(date(connector.lastAttemptAt)) : '—'} · ${esc(t('Last success', 'கடைசியாக வெற்றி'))} · ${connector.lastSuccessAt ? esc(date(connector.lastSuccessAt)) : '—'}</p>
    ${connector.enabled ? `<p class="small">${esc(t('Next run', 'அடுத்த இயக்கம்'))} · ${esc(date(connector.nextRunAt))}</p>` : ''}
    ${error ? `<p class="warning">${esc(error)}</p>` : ''}
    ${can('ingest') || can('publish') ? `<div class="row">${connector.enabled && can('ingest') ? action(t('Run now', 'இப்போது இயக்கு'), run, 'button secondary') : ''}${can('publish') ? action(connector.enabled ? t('Turn off', 'நிறுத்து') : t('Turn on', 'இயக்கு'), toggle, 'button secondary') : ''}</div>` : ''}
  </article>`
}

function connectorForm(ctx, profiles) {
  const { t, esc, form, write, refresh, toast, can } = ctx
  if (!can('publish')) return ''
  const kinds = Object.entries(connectorKinds).map(([key, names]) => `<option value="${key}">${esc(t(...names))}</option>`).join('')
  const options = [`<option value="">${esc(t('Standard register (kw.csv.v1)', 'நிலையான பதிவேடு (kw.csv.v1)'))}</option>`,
    ...profiles.map(profile => `<option value="${esc(profile.code)}">${esc(profile.code)} · v${esc(profile.profileVersion)}</option>`)]
  return `<section class="panel stack">
    <h3>${t('Add an automatic feed', 'தானியங்கு தரவு மூலத்தைச் சேர்க்கவும்')}</h3>
    <p class="muted small">${t('The worker fetches this source on the schedule and applies it through the same reviewed register path as an upload. Addresses carry no passwords; credentials stay in the server configuration.', 'பணியாளர் இந்த மூலத்தை அட்டவணைப்படி பெற்று, பதிவேற்றம் போலவே ஆய்வு செய்யப்பட்ட பதிவேட்டுப் பாதையில் பயன்படுத்தும். முகவரிகளில் கடவுச்சொற்கள் இருக்காது; நற்சான்றுகள் சேவையக அமைப்பில் வைக்கப்படும்.')}</p>
    ${form(`<label>${t('Name', 'பெயர்')}<input name="name" pattern="[a-z0-9][a-z0-9-]{1,62}" required></label>
      <label>${t('Source type', 'மூல வகை')}<select name="kind">${kinds}</select></label>
      <label>${t('Address or file name', 'முகவரி அல்லது கோப்புப் பெயர்')}<input name="endpoint" maxlength="2048" spellcheck="false" placeholder="https://… · works.csv"></label>
      <label>${t('Input profile', 'உள்ளீட்டுச் சுயவிவரம்')}<select name="profile">${options.join('')}</select></label>
      <label>${t('Fetch every (minutes)', 'ஒவ்வொரு எத்தனை நிமிடத்திற்கும் பெறு')}<input name="interval" type="number" min="5" max="10080" value="60" required></label>`,
      async data => {
        const kind = data.get('kind')
        const profile = data.get('profile')
        await write('connectors', {
          name: data.get('name').trim(),
          kind,
          ...(kind === 'postgres_view' ? {} : { endpoint: data.get('endpoint').trim() }),
          ...(profile ? { mappingKey: profile } : {}),
          intervalMinutes: Number(data.get('interval'))
        })
        await refresh()
        toast(t('Feed added. It runs at its next scheduled time.', 'தரவு மூலம் சேர்க்கப்பட்டது. திட்டமிட்ட நேரத்தில் இயங்கும்.'))
      }, t('Add feed', 'மூலத்தைச் சேர்'))}
  </section>`
}

export async function renderData(ctx) {
  const { t, esc, all, get, date, label, link, can } = ctx
  const [feeds, profiles, batches, conflicts, connectors] = await Promise.all([
    get('sources'),
    all('mappings'),
    all('imports'),
    all('conflicts?state=open'),
    all('connectors')
  ])
  const source = feeds.find(feed => feed.source === 'register')
  const published = profiles.filter(profile => profile.state === 'published')
  return `<div class="stack">
    <div class="grid">${feeds.map(feed => sourceCard(ctx, feed)).join('')}</div>
    <section class="stack">
      <h2>${t('Automatic feeds', 'தானியங்கு தரவு மூலங்கள்')} · ${connectors.length}</h2>
      <div class="grid">${connectors.map(connector => connectorRow(ctx, connector)).join('') || `<p class="muted">${t('No automatic feeds yet. Uploads still work.', 'தானியங்கு மூலங்கள் இன்னும் இல்லை. பதிவேற்றங்கள் தொடர்ந்து செயல்படும்.')}</p>`}</div>
      ${connectorForm(ctx, published)}
    </section>
    <section class="panel stack">
      <h2>${t('Input profiles', 'உள்ளீட்டுச் சுயவிவரங்கள்')} · ${profiles.length}</h2>
      ${profiles.map(profile => profileRow(ctx, profile)).join('') || `<p class="muted">${t('No input profiles yet. The standard register columns apply.', 'இன்னும் உள்ளீட்டுச் சுயவிவரங்கள் இல்லை. நிலையான பதிவேட்டு நிரல்கள் பொருந்தும்.')}</p>`}
    </section>
    ${draftForm(ctx)}
    ${source && (can('ingest') && can('upload')) ? uploadForm(ctx, source, published) : ''}
    <section class="panel stack">
      <h2>${t('Staged uploads', 'பதிவேற்றப்பட்ட கோப்புகள்')} · ${batches.length}</h2>
      ${batches.map(batch => `<div class="between">
        ${link('import', batch.id, batch.fileName || batch.id)}
        <span class="muted small">${esc(date(batch.createdAt))}</span>
        ${stateBadge(ctx, batchStates, batch.state)}
      </div>`).join('') || `<p class="muted">${t('No uploads yet.', 'கோப்புகள் எதுவும் இல்லை.')}</p>`}
    </section>
    <section class="panel stack">
      <h2>${t('Open conflicts', 'தீர்க்கப்படாத முரண்பாடுகள்')} · ${conflicts.length}</h2>
      ${conflicts.map(conflict => `<p>${esc(conflict.workId)} · ${esc(label(conflict.kind))} · ${esc(conflict.reason)}</p>`).join('') || `<p class="muted">${t('No open conflicts.', 'தீர்க்கப்படாத முரண்பாடுகள் இல்லை.')}</p>`}
    </section>
  </div>`
}

export async function renderImport(ctx, id) {
  const { t, esc, get, all, date, label, action, write, refresh, can, money } = ctx
  const path = 'imports/' + id
  const [batch, issues, profiles] = await Promise.all([get(path), all(path + '/issues'), all('mappings')])
  const profile = batch.mappingId ? profiles.find(item => item.id === batch.mappingId) : undefined
  const publish = async () => {
    await write(path + '/commit', { checksum: batch.checksum }, batch.version)
    await refresh()
  }
  const download = async () => {
    const bytes = await get(`artifacts/${batch.artifactId}/content`)
    const url = URL.createObjectURL(new Blob([bytes], { type: 'application/octet-stream' }))
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = batch.fileName || 'register'
    anchor.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  const rows = batch.previewRows || []
  return `<div class="stack">
    <div><a href="#data" class="button secondary">${t('All uploads', 'அனைத்துப் பதிவேற்றங்கள்')}</a></div>
    <section class="panel stack">
      <div class="between"><h2>${esc(batch.fileName || batch.id)}</h2>${stateBadge({ t, esc, label }, batchStates, batch.state)}</div>
      <p>${esc(batch.validRows)} ${t('valid', 'சரி')} · ${esc(batch.invalidRows)} ${t('issues', 'சிக்கல்கள்')}</p>
      <p class="small">${t('Input profile', 'உள்ளீட்டுச் சுயவிவரம்')} · ${profile ? `${esc(profile.code)} v${esc(profile.profileVersion)}` : t('Standard register (kw.csv.v1)', 'நிலையான பதிவேடு (kw.csv.v1)')}</p>
      <p class="small muted">SHA-256 · ${esc(batch.checksum)}</p>
      ${can('publish') && can('download') ? action(t('Download original', 'அசல் கோப்பைப் பதிவிறக்கு'), download, 'button secondary') : ''}
    </section>
    ${issues.length ? `<section class="panel stack">
      <h2>${t('Correct and upload again', 'திருத்தி மீண்டும் பதிவேற்றவும்')}</h2>
      ${issues.map(issue => `<p>${issue.row ? t('Record', 'பதிவு') + ' ' + esc(issue.row) : t('File', 'கோப்பு')} · ${esc(issue.column)} · ${esc(issue.message)}</p>`).join('')}
    </section>` : ''}
    ${rows.length ? `<section class="panel stack">
      <h2>${t('Preview', 'முன்னோட்டம்')} · ${rows.length} / ${esc(batch.validRows)}</h2>
      ${rows.map(row => `<details>
        <summary>${esc(row.code)} · ${esc(row.name)} · ${esc(money(row.estimatePaise))}</summary>
        <table><tbody>${Object.entries(row).map(([key, value]) => `<tr><th>${esc(key)}</th><td>${esc(typeof value === 'object' ? JSON.stringify(value) : String(value))}</td></tr>`).join('')}</tbody></table>
      </details>`).join('')}
    </section>` : ''}
    ${batch.state === 'preview' ? `<section class="panel stack">
      <p>${t('A different officer must check the original file and publish this exact checksum. Publishing replaces the register values for the works in this file.', 'மற்றொரு அலுவலர் அசல் கோப்பைச் சரிபார்த்து இதே அடையாளத்தை வெளியிட வேண்டும். வெளியிடுவது இந்தக் கோப்பின் பணிகளுக்கான பதிவேட்டு மதிப்புகளை மாற்றும்.')}</p>
      ${can('publish') ? action(t('Publish reviewed register', 'ஆய்வு செய்த பதிவேட்டை வெளியிடுக'), publish) : ''}
    </section>` : ''}
  </div>`
}
