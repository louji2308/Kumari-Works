import {icon, floatField, passwordField} from './ui.js'

const isLoopback = hostname => ['localhost','127.0.0.1','[::1]'].includes(hostname)

export function developmentOrigin(location) {
  return location.protocol === 'http:' && isLoopback(location.hostname)
}

export function selectApiOrigin(location, override, t) {
  if (!developmentOrigin(location)) {
    if (location.protocol !== 'https:') throw Error(t('Open Kumari Works over HTTPS.','Kumari Works தளத்தை HTTPS மூலம் திறக்கவும்.'))
    return location.origin
  }
  try {
    const value = override.trim()
    const target = new URL(value)
    if ((target.protocol === 'https:' || target.protocol === 'http:' && isLoopback(target.hostname))
      && value.replace(/\/$/,'') === target.origin) return target.origin
  } catch {}
  throw Error(t('Enter an HTTPS or loopback API origin, including its port if needed.','HTTPS அல்லது உள்ளூர் API முகவரியை, தேவைப்பட்டால் போர்ட்டுடன், உள்ளிடவும்.'))
}

export function enrollmentMarkup(t) {
  return `<div data-enrollment>
    <form data-invite-entry class="auth-form">
      ${floatField({id:'invitationCode',label:t('Invitation code','அழைப்புக் குறியீடு'),type:'password',attributes:'name="invitation" autocomplete="off" spellcheck="false" required'})}
      <button type="submit" class="action">${t('Continue','தொடரவும்')}</button>
    </form>
    <form data-enroll-credentials class="auth-form" hidden>
      <p class="account-line" data-enroll-first tabindex="-1">${t('Account','கணக்கு')} <strong data-enroll-user></strong></p>
      <div class="enroll-scan">
        <div class="qr"><img class="auth-qr" data-enroll-qr alt="${t('Authenticator setup QR code','அங்கீகார அமைப்பு QR குறியீடு')}" width="176" height="176"></div>
        <div class="enroll-details">
          <div>
            <span class="secret-label">${t('Setup key','அமைப்புச் சாவி')}</span>
            <output class="auth-secret" data-enroll-key></output>
          </div>
          <small>${t('Expires','காலாவதி நேரம்')} <span data-enroll-expiry></span></small>
        </div>
      </div>
      <div class="callout">${icon('info',19)}<div>${t('Scan this QR code using your authenticator app, or enter the setup key manually.','அங்கீகாரச் செயலியில் QR குறியீட்டை ஸ்கேன் செய்யவும் அல்லது அமைப்புச் சாவியை உள்ளிடவும்.')}</div></div>
      ${passwordField({id:'newPassword',label:t('New password','புதிய கடவுச்சொல்'),reveal:t('Show password','கடவுச்சொல்லைக் காட்டவும்'),
        attributes:'name="password" autocomplete="new-password" minlength="12" maxlength="1024" aria-describedby="enroll-password-hint" required',
        hint:`<small id="enroll-password-hint">${t('Use at least 12 characters.','குறைந்தது 12 எழுத்துகளைப் பயன்படுத்தவும்.')}</small>`})}
      ${floatField({id:'enrollCode',label:t('Authenticator code','அங்கீகாரக் குறியீடு'),attributes:'name="code" inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required'})}
      <button type="submit" class="action">${t('Activate account','கணக்கைச் செயல்படுத்தவும்')}</button>
    </form>
  </div>`
}

export function bindEnrollment({container,t,date,api,problem,warn,onComplete}) {
  const entry = container.querySelector('[data-invite-entry]')
  const credentials = container.querySelector('[data-enroll-credentials]')
  const image = container.querySelector('[data-enroll-qr]')
  const key = container.querySelector('[data-enroll-key]')
  const request = new AbortController()
  let invitation
  let username
  let qr
  function cleanup() {
    request.abort()
    if (qr) URL.revokeObjectURL(qr)
    image.removeAttribute('src')
    key.textContent = ''
    entry.reset()
    credentials.reset()
    invitation = username = qr = undefined
  }
  function submit(form, run) {
    form.onsubmit = async event => {
      event.preventDefault()
      const button = form.querySelector('button[type=submit]')
      button.disabled = true
      warn('')
      try {
        await run()
      } catch (error) {
        if (!request.signal.aborted && container.isConnected) warn(problem(error))
      } finally {
        button.disabled = false
      }
    }
  }
  submit(entry, async () => {
    const code = entry.elements.invitation.value.trim()
    const result = await api().request('auth/enrollment/start',{body:{invitation:code},signal:request.signal})
    if (request.signal.aborted || !container.isConnected) return
    const bytes = Uint8Array.from(atob(result.qrPng), char => char.charCodeAt(0))
    qr = URL.createObjectURL(new Blob([bytes],{type:'image/png'}))
    username = result.username
    invitation = code
    image.src = qr
    key.textContent = result.setupKey
    container.querySelector('[data-enroll-user]').textContent = username
    container.querySelector('[data-enroll-expiry]').textContent = date(result.expiresAt)
    entry.reset()
    entry.hidden = true
    credentials.hidden = false
    // Start at the top of step two, so the QR code is in view.
    credentials.querySelector('[data-enroll-first]').focus({preventScroll:true})
    container.closest('.stage')?.scrollTo(0,0)
  })
  submit(credentials, async () => {
    const {password,code} = credentials.elements
    const body = {invitation,password:password.value,code:code.value}
    let result
    try {
      result = await api().request('auth/enrollment/complete',{body,signal:request.signal})
    } finally {
      password.value = code.value = ''
    }
    if (request.signal.aborted || !container.isConnected) return
    if (!result.activated) throw Error(t('Account activation could not be confirmed.','கணக்குச் செயல்பாட்டை உறுதிசெய்ய முடியவில்லை.'))
    const user = username
    cleanup()
    onComplete(user)
  })
  entry.elements.invitation.focus()
  return cleanup
}

export function clearIdentitySecrets(container = document) {
  for (const output of container.querySelectorAll('[data-private-invitation]')) {
    output.hidden = true
    output.querySelector('code').textContent = ''
    output.querySelector('time').textContent = ''
  }
}

const roleNamesTa = {
  acc:'கணக்குப் பிரிவு', ae:'உதவிப் பொறியாளர்', aee:'உதவிச் செயற்பொறியாளர்',
  bdo:'வட்டார வளர்ச்சி அலுவலர்', col:'மாவட்ட மேற்பார்வை', data:'பதிவேடு இயக்குநர்',
  os:'பணி மேற்பார்வையாளர்', pd:'திட்ட இயக்குநர்', prep:'பட்டியல் தயாரிப்பாளர்',
  qc:'தர ஆய்வாளர்', review:'கூர்ந்தாய்வு அலுவலர்', vp:'பரிந்துரை அலுவலர்'
}

const statuses = {
  pending: ['Pending setup','அமைப்பு நிலுவை'],
  active: ['Active','செயலில் உள்ளது'],
  suspended: ['Suspended','இடைநீக்கம்']
}

function scopeInputs({t,esc}, options, officer = {}) {
  function choices(field, name, rows) {
    const values = officer[field] ?? []
    return `<fieldset class="stack account-options"><legend>${name}</legend><div class="grid">${rows.map(row =>
      `<label><input type="checkbox" name="${field}" value="${esc(row.id)}"${values.includes(row.id) ? ' checked' : ''}>${esc(row.name)}</label>`).join('')}</div></fieldset>`
  }
  return `<div class="grid">
    <label>${t('Role','பொறுப்பு')}<select name="role" required>
      <option value="">${t('Choose a role','பொறுப்பைத் தேர்ந்தெடுக்கவும்')}</option>
      ${options.roles.map(role => `<option value="${esc(role.code)}"${officer.role === role.code ? ' selected' : ''}>${esc(t(role.name,roleNamesTa[role.code]))}</option>`).join('')}
    </select></label>
    <label>${t('Approval limit in paise (optional)','ஒப்புதல் வரம்பு பைசாவில் (விருப்பம்)')}
      <input name="limitPaise" type="number" min="0" max="9007199254740991" step="1" value="${esc(officer.limitPaise)}">
    </label>
    </div>
    <div class="stack account-scope">
      <label class="account-all"><input name="district" type="checkbox"${officer.district ? ' checked' : ''}>${t('District-wide access','மாவட்டம் முழுவதும் அணுகல்')}</label>
      <div class="stack account-limited">
        <small>${t('Choose one or more blocks or schemes for scoped access.','வரையறுக்கப்பட்ட அணுகலுக்கு ஒன்று அல்லது அதற்கு மேற்பட்ட வட்டாரங்கள் அல்லது திட்டங்களைத் தேர்ந்தெடுக்கவும்.')}</small>
        ${choices('blockIds',t('Blocks','வட்டாரங்கள்'),options.blocks)}
        ${choices('schemes',t('Schemes','திட்டங்கள்'),options.schemes.map(name => ({id:name,name})))}
      </div>
    </div>`
}

function scopePayload(fields) {
  const limit = fields.get('limitPaise')
  const district = fields.has('district')
  return {
    role:fields.get('role'),
    district,
    blockIds:district ? [] : fields.getAll('blockIds'),
    schemes:district ? [] : fields.getAll('schemes'),
    ...(limit ? {limitPaise:Number(limit)} : {})
  }
}

function exposeInvitation(account, result, ctx) {
  clearIdentitySecrets()
  account.open = true
  const output = account.querySelector('[data-private-invitation]')
  const code = output.querySelector('code')
  const time = output.querySelector('time')
  code.textContent = result.invitation
  time.textContent = ctx.date(result.expiresAt)
  output.hidden = false
  code.focus()
}

export async function renderOfficers(ctx) {
  const {t,esc,date,label,get,all,form,action,toast,write,refresh} = ctx
  const [options,officers] = await Promise.all([get('identity/options'),all('identity/officers')])
  const reason = `<label>${t('Reason','காரணம்')}<textarea name="reason" rows="2" maxlength="500" required></textarea></label>`
  const create = form(`<div class="grid">
    <label>${t('Username','பயனர் பெயர்')}<input name="username" autocapitalize="none" spellcheck="false" autocomplete="off" required></label>
    <label>${t('Display name','காட்சிப் பெயர்')}<input name="displayName" required></label></div>
    ${scopeInputs(ctx,options)}`, async fields => {
    await write('identity/officers',{username:fields.get('username').trim(),displayName:fields.get('displayName').trim(),...scopePayload(fields)})
    await refresh()
    toast(t('Officer account created. Issue an enrollment invitation from the account.','அலுவலர் கணக்கு உருவாக்கப்பட்டது. கணக்கிலிருந்து பதிவுக்கான அழைப்பை வழங்கவும்.'))
  },t('Create account','கணக்கை உருவாக்கவும்'))

  const accounts = officers.map(officer => {
    const path = 'identity/officers/'+encodeURIComponent(officer.id)
    const suspended = officer.status === 'suspended'
    const active = officer.status === 'active'
    const status = suspended ? 'restore' : 'suspend'
    const kind = active ? 'recovery' : 'enrollment'
    const statusTitle = suspended ? t('Restore account','கணக்கை மீட்டமைக்கவும்') : t('Suspend account','கணக்கை இடைநீக்கவும்')
    const inviteTitle = active ? t('Issue recovery invitation','மீட்பு அழைப்பை வழங்கவும்') : t('Issue enrollment invitation','பதிவு அழைப்பை வழங்கவும்')
    const blockNames = officer.blockIds?.map(id => options.blocks.find(block => block.id === id)?.name ?? id)
    const statusText = statuses[officer.status] ? t(...statuses[officer.status]) : label(officer.status)
    const copy = action(t('Copy invitation code','அழைப்புக் குறியீட்டை நகலெடுக்கவும்'),async event => {
      const code = event.target.closest('[data-private-invitation]')?.querySelector('code')
      if (!code?.textContent) return
      await navigator.clipboard.writeText(code.textContent)
      toast(t('Invitation copied. Share it privately with the officer.','அழைப்பு நகலெடுக்கப்பட்டது. அலுவலரிடம் தனிப்பட்ட முறையில் பகிரவும்.'))
    },'secondary')
    const dismiss = action(t('Hide code','குறியீட்டை மறைக்கவும்'),refresh,'secondary')
    return `<details class="panel" data-officer="${esc(officer.id)}"><summary>${esc(officer.displayName)} · ${esc(officer.username)}
      <span class="badge${active ? ' positive' : ''}">${esc(statusText)}</span></summary>
      <div class="stack">
        <p>${esc(t(options.roles.find(role => role.code === officer.role)?.name ?? label(officer.role),roleNamesTa[officer.role]))} · ${officer.district ? t('District-wide access','மாவட்டம் முழுவதும் அணுகல்') : t('Scoped access','வரையறுக்கப்பட்ட அணுகல்')}</p>
        <div class="grid">
          <div><strong>${t('Blocks','வட்டாரங்கள்')}</strong><p>${esc(blockNames?.join(', ') || '—')}</p></div>
          <div><strong>${t('Schemes','திட்டங்கள்')}</strong><p>${esc(officer.schemes?.join(', ') || '—')}</p></div>
        </div>
        <details class="panel"><summary>${t('Edit access','அணுகலைத் திருத்தவும்')}</summary>${form(scopeInputs(ctx,options,officer)+reason,async fields => {
          await write(path+'/access',{...scopePayload(fields),reason:fields.get('reason').trim()},officer.version)
          await refresh()
          toast(t('Account access updated.','கணக்கு அணுகல் புதுப்பிக்கப்பட்டது.'))
        },t('Save access','அணுகலைச் சேமிக்கவும்'))}</details>
        <details class="panel"><summary>${statusTitle}</summary>
          ${suspended ? `<p>${t('The officer needs a fresh enrollment invitation after restoration.','மீட்டமைத்த பின் அலுவலருக்குப் புதிய பதிவு அழைப்பு தேவை.')}</p>` : ''}
          ${form(reason,async fields => {
            await write(path+'/status',{action:status,reason:fields.get('reason').trim()},officer.version)
            await refresh()
            toast(suspended ? t('Account restored to pending setup.','கணக்கு மீண்டும் அமைப்பு நிலுவையில் உள்ளது.') : t('Account suspended.','கணக்கு இடைநீக்கம் செய்யப்பட்டது.'))
          },statusTitle)}</details>
        ${suspended ? '' : `<details class="panel"><summary>${inviteTitle}</summary>
          ${active ? `<p>${t('Issuing recovery immediately revokes the officer’s credentials and sessions.','மீட்பு அழைப்பு வழங்கியதும் அலுவலரின் அணுகல் சான்றுகளும் அமர்வுகளும் உடனடியாக ரத்தாகும்.')}</p>` : ''}
          ${form(reason,async fields => {
            clearIdentitySecrets()
            const result = await write(path+'/invite',{kind,reason:fields.get('reason').trim()},officer.version)
            const page = await refresh()
            const account = page?.querySelector(`[data-officer="${CSS.escape(officer.id)}"]`)
            if (account?.isConnected) exposeInvitation(account,result,ctx)
          },inviteTitle)}</details>`}
        <section class="stack panel" data-private-invitation hidden>
          <h3>${t('Private invitation code','தனிப்பட்ட அழைப்புக் குறியீடு')}</h3>
          <p>${t('Share this code directly with the officer. It is displayed once.','இந்தக் குறியீட்டை அலுவலரிடம் நேரடியாகப் பகிரவும். இது ஒருமுறை மட்டுமே காட்டப்படும்.')}</p>
          <code class="auth-secret" tabindex="-1"></code>
          <small>${t('Expires','காலாவதி நேரம்')} <time></time></small>
          <div class="row">${copy}${dismiss}</div>
        </section>
      </div></details>`
  })
  return `<details class="panel"><summary>${t('Create officer account','அலுவலர் கணக்கை உருவாக்கவும்')}</summary>${create}</details>
    ${accounts.length ? accounts.join('') : `<p class="panel">${t('No officer accounts found.','அலுவலர் கணக்குகள் எதுவும் இல்லை.')}</p>`}`
}
