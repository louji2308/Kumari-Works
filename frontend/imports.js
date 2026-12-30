const formats = {
  csv: ['csv', 'text/csv'],
  json: ['normalized_json', 'application/json'],
  xml: ['xml', 'application/xml'],
  xlsx: ['xlsx', 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet']
}

function uploadForm(ctx, source) {
  const { t, form, upload, write, go } = ctx
  const completed = new WeakMap()
  return `<section class="panel stack">
    <h2>${t('Stage a register', 'பதிவேட்டைப் பதிவேற்றுக')}</h2>
    <p class="muted">${t('Use the register columns. Up to 1,000 works, 8 MiB. A second officer reviews each batch.', 'பதிவேட்டின் நிரல்களைப் பயன்படுத்துக. அதிகபட்சம் 1,000 பணிகள், 8 MiB. மற்றொரு அலுவலர் சரிபார்ப்பார்.')}</p>
    ${form(`<label>CSV · JSON · XML · Excel<input name="file" type="file" accept=".csv,.json,.xml,.xlsx" required></label>`,
      async data => {
        const file = data.get('file')
        const ext = file.name.split('.').pop().toLowerCase()
        if (!Object.hasOwn(formats, ext) || !file.size || file.size > 8 * 1024 ** 2) {
          throw Error(t('Choose a supported file up to 8 MiB.', '8 MiB வரையிலான ஆதரிக்கப்படும் கோப்பைத் தேர்வு செய்க.'))
        }
        const [format, mime] = formats[ext]
        const artifact = completed.get(file) || await upload(file, {kind: 'import', fileName: file.name, mime})
        completed.set(file, artifact)
        const job = await write('imports', {
          sourceId: source.sourceId, artifactId: artifact.id, mappingVersion: 'kw.csv.v1', format
        })
        completed.delete(file)
        go('import', job.resourceIds[0])
      }, t('Check file', 'கோப்பைச் சரிபார்'))}
    </section>`
}

function sourcePanel(ctx, source) {
  const { t, esc, date, label, can, action, write, get, refresh, toast } = ctx
  const sync = async () => {
    const job = await write(`sources/${source.sourceId}/sync`, {kind: 'reconcile'})
    for (let i = 0; i < 20; i++) {
      const status = await get('jobs/' + job.id)
      if (status.state === 'succeeded' || status.state === 'failed') {
        await refresh()
        toast(status.state === 'succeeded' ? t('Source refreshed', 'தரவு புதுப்பிக்கப்பட்டது') : t('Sync failed. Check the source.', 'ஒத்திசைவு தோல்வியடைந்தது. தரவு மூலத்தைச் சரிபார்.'))
        return
      }
      await new Promise(resolve => setTimeout(resolve, 1000))
    }
    toast(t('Still queued. Refresh to check source health.', 'வரிசையில் உள்ளது. நிலையைப் புதுப்பித்துப் பார்க்கவும்.'))
  }
  return `<section class="panel stack">
    <div class="between"><h2>${t('Source health', 'தரவு நிலை')}</h2><span class="badge">${esc(label(source.state))}</span></div>
    <p>${esc(source.source)} · ${t('Last success', 'கடைசியாகப் புதுப்பித்தது')} ${source.lastSuccess ? esc(date(source.lastSuccess)) : '—'}</p>
    <p>${t('Complete through', 'முழுத் தரவு உள்ள நாள்')} ${source.completeThrough ? esc(date(source.completeThrough)) : '—'}</p>
    ${source.lastErrorCode ? `<p class="warning">${esc(label(source.lastErrorCode))}</p>` : ''}
    ${can('ingest') && source.source === 'register' ? action(t('Sync register', 'ஒத்திசைக்க'), sync, 'button secondary') : ''}
  </section>`
}

function status(ctx, state) {
  const {t} = ctx
  const titles = {
    preview: t('Ready for review', 'ஆய்வுக்குத் தயார்'),
    committed: t('Published', 'வெளியிடப்பட்டது'),
    incomplete: t('Missing information', 'தகவல் தேவை'),
    rejected: t('Invalid data', 'தவறான தரவு'),
    validating: t('Checking', 'சரிபார்க்கிறது')
  }
  return `<span class="badge">${titles[state] || ctx.esc(state)}</span>`
}

function conflictItem(ctx, conflict) {
  const { can, t, esc, label, link, form, action, get, write, refresh, me } = ctx
  const ref = conflict.references[0]
  let chosen
  const load = async event => {
    const panel = event.target.closest('article')
    const decisions = await get(`works/${conflict.workId}/eligibility`)
    chosen = decisions.items[0]?.references[0]
    if (!chosen) throw Error(t('Missing current source.', 'தற்போதைய மூலம் இல்லை.'))
    panel.querySelector('output').textContent = [chosen.externalKey, t('Revision', 'பதிப்பு') + ' ' + chosen.revision,
      chosen.effectiveAt, 'SHA-256 ' + chosen.hash].join(' · ')
    panel.querySelector('.correction').hidden = false
    event.target.hidden = true
  }
  const resolve = async data => {
    if (!chosen) throw Error(t('Review the current source.', 'தற்போதைய தரவைச் சரிபார்க்கவும்.'))
    await write(`conflicts/${conflict.id}/resolve`, {
      chosen, reason: data.get('reason'), orderRef: data.get('order')
    }, conflict.version)
    await refresh()
  }
  return `<article class="stack">
    <div class="between">${link('work', conflict.workId, ref?.externalKey || conflict.workId)}
      <strong>${esc(label(conflict.kind))}</strong></div>
    <p>${esc(conflict.reason)}</p>
    ${can('publish') && me.mode === 'test' ? `<div class="stack">
      ${action(t('Review correction', 'திருத்தத்தைச் சரிபார்'), load, 'button secondary')}
      <output class="small muted"></output>
      <div class="correction" hidden>
      ${form(`
        <label>${t('Order reference', 'ஆணை எண்')}<input name="order" maxlength="500" required></label>
        <label>${t('Reason', 'காரணம்')}<textarea name="reason" maxlength="500" required></textarea></label>`,
        resolve, t('Confirm corrected source', 'திருத்தப்பட்ட தரவை உறுதிசெய்'))}
      </div>
    </div>` : ''}
  </article>`
}

async function queue(ctx) {
  const { t, esc, can, link, all, get, date } = ctx
  const [feeds, batches, conflicts] = await Promise.all([get('sources'), all('imports'), all('conflicts?state=open')])
  const source = feeds.find(feed => feed.source === 'register')
  return `<div class="stack">
    <div class="grid">
      ${feeds.map(feed => sourcePanel(ctx, feed)).join('')}
      ${source && can('ingest') && can('upload') ? uploadForm(ctx, source) : ''}
    </div>
    <section class="panel stack">
      <h2>${t('Import review', 'இறக்குமதி ஆய்வு')} · ${batches.length}</h2>
      ${batches.map(batch => `<div class="between">
        ${link('import', batch.id, batch.fileName || batch.id)}
        <span class="muted small">${esc(date(batch.createdAt))}</span>
        ${status(ctx, batch.state)}
      </div>`).join('') || `<p class="muted">${t('No uploads yet.', 'கோப்புகள் எதுவும் இல்லை.')}</p>`}
    </section>
    <section class="panel stack">
      <h2>${t('Open conflicts', 'தீர்க்கப்படாத முரண்பாடுகள்')} · ${conflicts.length}</h2>
      ${conflicts.map(conflict => conflictItem(ctx, conflict)).join('')}
    </section>
  </div>`
}

async function review(ctx) {
  const { id, esc, t, get, all, action, write, link, refresh, can, money } = ctx
  const path = 'imports/' + id
  const [batch, issues] = await Promise.all([get(path), all(path + '/issues')])
  const publish = async () => {
    await write(path + '/commit', {checksum: batch.checksum}, batch.version)
    await refresh()
  }
  const download = async () => {
    const bytes = await get(`artifacts/${batch.artifactId}/content`)
    const url = URL.createObjectURL(new Blob([bytes], {type:'application/octet-stream'}))
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = batch.fileName || 'register'
    anchor.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  const rows = batch.previewRows || []
  return `<div class="stack">
    <div>${link('imports', '', t('All imports', 'இறக்குமதிகள்'))}</div>
    <section class="panel stack">
      <div class="between"><h2>${esc(batch.fileName || batch.id)}</h2>${status(ctx, batch.state)}</div>
      <p>${batch.validRows} ${t('valid', 'சரி')} · ${batch.invalidRows} ${t('issues', 'சிக்கல்கள்')}</p>
      <p class="small muted">SHA-256 · ${esc(batch.checksum)}</p>
      ${can('publish') && can('download') ? action(t('Download original', 'கோப்பைப் பதிவிறக்கு'),download,'button secondary') : ''}
    </section>
    ${issues.length ? `<section class="panel stack">
      <h2>${t('Correct and upload again', 'திருத்தி மீண்டும் பதிவேற்றுக')}</h2>
      ${issues.map(i => `<p>${i.row ? t('Record', 'பதிவு') + ' ' + i.row : t('File', 'கோப்பு')} · ${esc(i.column)} · ${esc(i.message)}</p>`).join('')}
      </section>` : ''}
    ${rows.length ? `<section class="panel stack">
      <h2>${t('Preview', 'முன்னோட்டம்')} · ${rows.length} / ${batch.validRows}</h2>
      ${rows.map(row => `<details>
        <summary>${esc(row.code)} · ${esc(row.name)} · ${esc(money(row.estimatePaise))}</summary>
        <table><tbody>${Object.entries(row).map(([key,value]) => `<tr><th>${esc(key)}</th><td>${esc(String(value))}</td></tr>`).join('')}</tbody></table>
      </details>`).join('')}
    </section>` : ''}
    ${batch.state === 'preview' ? `<section class="panel stack">
      <p>${t('A different officer must check the original file and publish this exact checksum.', 'மற்றொரு அலுவலர் கோப்பைச் சரிபார்த்து இதே அடையாளத்துடன் வெளியிட வேண்டும்.')}</p>
      ${can('publish') ? action(t('Publish reviewed register', 'பதிவேட்டை வெளியிடுக'),publish) : ''}
    </section>` : ''}
  </div>`
}

export async function render(ctx) {
  return ctx.route === 'import' ? review(ctx) : queue(ctx)
}
