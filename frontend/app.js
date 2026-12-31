import { kumari } from '/integration/client.mjs'
import { overview, register, detail } from './works.js'
import { render as workflow } from './workflow.js'
import { render as district } from './district.js'
import { render as imports } from './imports.js'
import { developmentOrigin, selectApiOrigin, enrollmentMarkup, bindEnrollment, clearIdentitySecrets } from './identity.js'
import { icon as glyph, floatField, passwordField } from './ui.js'

const app = document.querySelector('#app')
const notice = document.querySelector('#notice')
    // The phone frame is laid out at its design size (426 x 884) and scaled to fit the window height
function fitFrame() {
    document.documentElement.style.setProperty('--fit', Math.max(0.5, Math.min(1, (innerHeight - 40) / 884)).toFixed(4))
}
fitFrame()
addEventListener('resize', fitFrame)
// Hardware keys drawn on the frame's edges (shown on desktop only, by CSS)
const hardwareKeys = '<i class="hw hw-mute" aria-hidden="true"></i><i class="hw hw-up" aria-hidden="true"></i><i class="hw hw-down" aria-hidden="true"></i><i class="hw hw-power" aria-hidden="true"></i>'
let locale = localStorage.getItem('kumari.language') === 'ta' ? 'ta' : 'en'
let session
let generation = 0
let callbacks = new Map()
let noticeTimer
const development = developmentOrigin(location)
let origin = development ? 'http://127.0.0.1:8080' : location.origin
let enrollmentCleanup
let enrolling = false
let loginUsername = ''
const t = (en, ta) => locale === 'ta' && ta ? ta : en
const esc = value => String(value ?? '').replace(/[&<>"']/g, char =>
    ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]))
const tamilLabels = {
    eligible_unbilled: 'பட்டியலிடத் தகுதி',
    verification_pending: 'சரிபார்ப்பு நிலுவை',
    measurement_pending: 'அளவீடு நிலுவை',
    not_due: 'இன்னும் நேரம் உள்ளது',
    evidence_missing: 'சான்று தேவை',
    uncertain: 'உறுதியற்றது',
    covered: 'பட்டியலிடப்பட்டது',
    reserved: 'ஒதுக்கப்பட்டது',
    disputed: 'சர்ச்சை',
    unsupported: 'ஆதரிக்கப்படவில்லை',
    eligible_provisional: 'தற்காலிகத் தகுதி',
    revision_required: 'திருத்தம் தேவை',
    current: 'நடப்பு',
    stale: 'பழைய தரவு',
    missing: 'முழுமையில்லை',
    degraded: 'தடை',
    conflict: 'முரண்பாடு',
    open: 'திறந்தது',
    held: 'நிறுத்தப்பட்டது',
    in_transit: 'அனுப்பப்பட்டது',
    resolved: 'தீர்க்கப்பட்டது',
    delivered: 'வழங்கப்பட்டது',
    acknowledged: 'பெறப்பட்டது',
    cancelled: 'ரத்து செய்யப்பட்டது',
    draft: 'வரைவு',
    submitted: 'சமர்ப்பிக்கப்பட்டது',
    returned: 'திருப்பப்பட்டது',
    approved: 'அங்கீகரிக்கப்பட்டது',
    rejected: 'நிராகரிக்கப்பட்டது',
    pending: 'நிலுவை',
    accepted: 'ஏற்கப்பட்டது',
    verified: 'சரிபார்க்கப்பட்டது',
    measure: 'அளவீடு',
    check: 'சரிபார்ப்பு',
    quality: 'தரம்',
    inspection: 'கள ஆய்வு',
    review: 'ஆய்வு',
    approve: 'ஒப்புதல்',
    fix: 'திருத்தம்',
    change: 'மாற்றம்',
    sync: 'ஒத்திசைவு',
    credit: 'வரவு',
    reverse: 'திருப்பம்',
    awaiting: 'எதிர்பார்ப்பு',
    partial: 'பகுதி',
    settled: 'செலுத்தப்பட்டது',
    reopened: 'மீண்டும் திறக்கப்பட்டது',
    reversal: 'திரும்பப் பெறுதல்',
    instruction: 'அறிவுறுத்தல்',
    tax: 'வரி',
    failed: 'தோல்வி',
    succeeded: 'வெற்றி',
    queued: 'வரிசையில்',
    published: 'வெளியிடப்பட்டது',
    retired: 'ஓய்வு',
    part: 'பகுதி பட்டியல்',
    final: 'இறுதிப் பட்டியல்',
    running: 'தொடர்',
    single: 'ஒற்றை',
    milestone: 'மைல்கல்',
}
const label = value => t(String(value ?? '—').replaceAll('_', ' ').replace(/^./, c => c.toUpperCase()),
    Object.hasOwn(tamilLabels, value) ? tamilLabels[value] : undefined)
const date = value => value ? new Date(value).toLocaleString(t('en-IN', 'ta-IN'), {
    timeZone: 'Asia/Kolkata',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
}) : '—'
const money = value => {
    if (!Number.isSafeInteger(value)) return '—'
    const absolute = Math.abs(value)
    const paise = absolute % 100
    return (value < 0 ? '−' : '') + '₹' + Math.floor(absolute / 100).toLocaleString('en-IN') +
        (paise ? '.' + String(paise).padStart(2, '0') : '')
}
const pages = {
    home: ['Overview', 'கண்ணோட்டம்', overview],
    works: ['Works register', 'பணிப் பதிவேடு', register],
    work: ['Work details', 'பணி விவரங்கள்', detail],
    tasks: ['Inbox', 'பணிப்பட்டி', workflow],
    task: ['Task details', 'பணி விவரம்', workflow],
    claims: ['Claims', 'பட்டியல்கள்', workflow],
    claim: ['Claim details', 'பட்டியல் விவரம்', workflow],
    alerts: ['Alerts', 'எச்சரிக்கைகள்', workflow],
    evidence: ['Evidence', 'சான்றுகள்', workflow],
    measurements: ['Measurements', 'அளவீடுகள்', workflow],
    imports: ['Data sources', 'தரவு மூலங்கள்', imports, 'source_read'],
    import: ['Import review', 'இறக்குமதி ஆய்வு', imports, 'source_read'],
    finance: ['Payments', 'பணப் பரிமாற்றம்', district, 'finance test'],
    planning: ['Planning', 'திட்டமிடல்', district, 'plan'],
    reports: ['Reports', 'அறிக்கைகள்', district, 'audit export'],
    admin: ['Administration', 'நிர்வாகம்', district, 'admin_read'],
}
const menu = {
    home: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
    works: 'M3 6h7l2 2h9v12H3z M3 11h18',
    tasks: 'M3 14l3-10h12l3 10v6H3z M3 14h6l1 2h4l1-2h6',
    claims: 'M5 3h14v18H5z M9 8h6 M9 12h6 M9 16h3',
    alerts: 'M5 16h14l-2-4V9a5 5 0 0 0-10 0v3z M10 20h4 M12 2v2',
    finance: 'M3 7h18v12H3z M3 11h18 M7 15h3',
    planning: 'M4 5h16v16H4z M8 3v4 M16 3v4 M4 10h16 M8 15l3 2 5-4',
    imports: 'M4 6a8 3 0 1 0 16 0a8 3 0 1 0-16 0 M4 6v12a8 3 0 1 0 16 0V6 M4 12a8 3 0 1 0 16 0',
    reports: 'M4 4v16h17 M9 15V9 M14 15V5 M19 15v-3',
    admin: 'M4 7h6m4 0h6M4 17h10m4 0h2 M10 5h4v4h-4z M14 15h4v4h-4z',
}
const icon = path => `<svg aria-hidden="true" viewBox="0 0 24 24"><path d="${path}"/></svg>`
const language = (css = 'secondary compact') => `<button type="button" class="${css}" id="language" lang="${t('ta','en')}">${t('தமிழ்','English')}</button>`
const link = (route, id, text, css = 'button secondary') =>
    `<a href="#${esc(route)}${id ? '/'+encodeURIComponent(id) : ''}" class="${esc(css)}">${esc(text)}</a>`

function toast(message) {
    notice.textContent = message
    notice.hidden = false
    clearTimeout(noticeTimer)
    noticeTimer = setTimeout(() => notice.hidden = true, 4500)
}
const authProblems = {
    INVITATION: ['This invitation has expired, has been used, or is invalid. Ask your identity administrator for a new invitation.', 'இந்த அழைப்பு காலாவதியானது, ஏற்கெனவே பயன்படுத்தப்பட்டது அல்லது தவறானது. புதிய அழைப்புக்கு அடையாள நிர்வாகியை அணுகவும்.'],
    ENROLLMENT_CODE: ['That code was not accepted. Check the Kumari Works entry and try its current six-digit code.', 'அந்தக் குறியீடு ஏற்கப்படவில்லை. Kumari Works பதிவைச் சரிபார்த்து, தற்போதைய ஆறு இலக்கக் குறியீட்டை முயற்சிக்கவும்.'],
    LOCKED: ['Too many failed attempts. Wait 15 minutes before signing in again.', 'பலமுறை உள்நுழைவு தோல்வியடைந்தது. மீண்டும் முயலும் முன் 15 நிமிடங்கள் காத்திருக்கவும்.'],
    AUTH_RATE_LIMIT: ['Too many requests. Wait a few minutes and try again.', 'அதிகமான கோரிக்கைகள். சில நிமிடங்கள் காத்திருந்து மீண்டும் முயற்சிக்கவும்.'],
    AUTH_BUSY: ['Sign-in is busy. Try again shortly.', 'உள்நுழைவுச் சேவை பரபரப்பாக உள்ளது. சற்று நேரத்தில் மீண்டும் முயற்சிக்கவும்.'],
    SIGN_IN_UNAVAILABLE: ['Sign-in is temporarily unavailable. Contact your identity administrator.', 'தற்காலிகமாக உள்நுழைய முடியவில்லை. அடையாள நிர்வாகியைத் தொடர்புகொள்ளவும்.']
}

function problem(error) {
    const translated = Object.hasOwn(authProblems, error.code) ? authProblems[error.code] : undefined
    const message = translated ? t(...translated) : error.status === 401 ? t('Sign-in failed or session expired.', 'உள்நுழைவு தோல்வி அல்லது அமர்வு முடிந்தது.') :
        error.status === 403 ? t('Your assignment does not allow this action.', 'இந்த செயலுக்கு அனுமதி இல்லை.') :
        error instanceof TypeError && /fetch|network/i.test(error.message) ?
        t('The API cannot be reached. Check the origin and connection.', 'சேவையக இணைப்பைச் சரிபார்க்கவும்.') :
        error.status >= 500 ? t('The server could not complete this request. Try again; if it continues, quote the reference below.', 'சேவையகத்தால் இந்தக் கோரிக்கையை முடிக்க இயலவில்லை. மீண்டும் முயற்சிக்கவும்; தொடர்ந்தால் கீழுள்ள குறிப்பை வழங்கவும்.') :
        error instanceof TypeError || !error.message ? t('This request could not be completed.', 'இந்தக் கோரிக்கையை முடிக்க இயலவில்லை.') :
        error.message
    return message + (error.requestId ? ' · ' + error.requestId : '')
}

function warn(message) {
    const warning = document.querySelector('#warning')
    if (!warning) return
    warning.textContent = message
    warning.hidden = !message
    if (message) warning.scrollIntoView({ block: 'nearest' })
}

function apiAt(override, tokenProvider) {
    origin = selectApiOrigin(location, override, t)
    return kumari(origin, tokenProvider)
}

// Sign in and account setup share one card. The switch re-renders only the panel below it.
function signIn(message = '') {
    generation++
    enrollmentCleanup?.()
    enrollmentCleanup = undefined
    clearIdentitySecrets(app)
    session = undefined
    callbacks.clear()
    notice.hidden = true
    document.documentElement.lang = locale
    document.title = 'Kumari Works'
    app.innerHTML = `<div class="phone-stage"><div class="device">${hardwareKeys}<div class="display"><i class="island" aria-hidden="true"></i><main id="page" class="auth phone-auth" tabindex="-1">
    <section class="card">
      <aside class="showcase">
        <button type="button" id="language" class="lang-pill" lang="${t('ta','en')}">${t('தமிழ்','English')}</button>
        <div class="showcase-copy">
          <img class="emblem" src="/images/tamil-nadu-emblem.png" width="52" height="52" alt="${t('Tamil Nadu Government emblem','தமிழ்நாடு அரசு சின்னம்')}">
          <p class="showcase-title">${t('Track public works, evidence and payments for Kanniyakumari district.','கன்னியாகுமரி மாவட்டப் பொதுப் பணிகள், சான்றுகள் மற்றும் கொடுப்பனவுகளைக் கண்காணிக்கவும்.')}</p>
        </div>
      </aside>
      <div class="auth-panel">
        <div class="switch" data-active="${enrolling ? 'setup' : 'signin'}">
          <span class="switch-thumb" aria-hidden="true"></span>
          <button type="button" class="switch-option" data-mode="signin" aria-pressed="${String(!enrolling)}">${t('Sign in','உள்நுழைக')}</button>
          <button type="button" class="switch-option" data-mode="setup" aria-pressed="${String(enrolling)}">${t('Set up account','கணக்கை அமைக்கவும்')}</button>
        </div>
        <div class="warning" id="warning" role="alert" hidden></div>
        <div class="auth-body" id="authBody"></div>
      </div>
    </section>
  </main></div></div></div>`
    if (message) warn(message)
    renderBody()
}

function setMode(mode) {
    const next = mode === 'setup'
    if (enrolling === next) return
    enrolling = next
    document.querySelector('.switch').dataset.active = mode
    document.querySelectorAll('[data-mode]').forEach(option =>
            option.setAttribute('aria-pressed', String(option.dataset.mode === mode)))
        // The form slides in from the side the switch thumb travels, so the two tabs read as one control
    document.querySelector('#authBody').dataset.dir = next ? 'forward' : 'back'
    warn('')
    renderBody()
}

function renderBody() {
    const body = document.querySelector('#authBody')
    enrollmentCleanup?.()
    enrollmentCleanup = undefined
    clearIdentitySecrets(app)
    if (enrolling) {
        body.innerHTML = `<h1>${t('Set up your account','உங்கள் கணக்கை அமைக்கவும்')}</h1>
      <p class="lead">${t('Use the invitation code from your identity administrator.','உங்கள் அடையாள நிர்வாகியிடமிருந்து பெற்ற அழைப்புக் குறியீட்டைப் பயன்படுத்தவும்.')}</p>
      ${enrollmentMarkup(t)}`
        enrollmentCleanup = bindEnrollment({
            container: body.querySelector('[data-enrollment]'),
            t,
            date,
            problem,
            warn,
            api: () => apiAt(origin),
            onComplete: username => {
                loginUsername = username
                setMode('signin')
                toast(t('Account activated. Sign in with your new password and the next authenticator code.', 'கணக்கு செயல்படுத்தப்பட்டது. புதிய கடவுச்சொல் மற்றும் அடுத்த அங்கீகாரக் குறியீட்டுடன் உள்நுழையவும்.'))
                document.querySelector('#livePass')?.focus()
            }
        })
        return
    }
    body.innerHTML = `<h1>${t('Welcome back','மீண்டும் வரவேற்கிறோம்')}</h1>
    <p class="lead">${t('Enter your username, password and the 6-digit code from your authenticator app.','பயனர் பெயர், கடவுச்சொல் மற்றும் அங்கீகாரச் செயலியில் உள்ள 6 இலக்கக் குறியீட்டை உள்ளிடவும்.')}</p>
    <form id="login" class="auth-form">
      <fieldset id="credentials">
        ${floatField({id:'liveUser',label:t('Username','பயனர் பெயர்'),attributes:`value="${esc(loginUsername)}" autocomplete="username" autocapitalize="none" spellcheck="false" required`})}
        ${passwordField({id:'livePass',label:t('Password','கடவுச்சொல்'),reveal:t('Show password','கடவுச்சொல்லைக் காட்டவும்'),attributes:'autocomplete="current-password" required'})}
        ${floatField({id:'liveCode',label:t('Authenticator code','அங்கீகாரக் குறியீடு'),attributes:'inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="one-time-code" required'})}
      </fieldset>
      <button type="submit" class="action">${t('Sign in','உள்நுழைக')}</button>
      ${development ? `<details class="dev-options">
        <summary>${t('Developer options','உருவாக்குநர் விருப்பங்கள்')}</summary>
        ${floatField({id:'liveOrigin',label:t('API origin','API முகவரி'),type:'url',attributes:`required value="${esc(origin)}"`})}
        <button id="useToken" type="button" class="action secondary">${t('Use a test token','சோதனை டோக்கன் பயன்படுத்தவும்')}</button>
        <div id="tokenLabel" hidden>${floatField({id:'liveToken',label:t('Test token','சோதனை டோக்கன்'),type:'password',attributes:'autocomplete="off" disabled required'})}</div>
      </details>` : ''}
      <p class="foot">${t('Need to reset your password or authenticator? Contact your identity administrator.','கடவுச்சொல் அல்லது அங்கீகாரச் செயலியை மீட்டமைக்க உங்கள் அடையாள நிர்வாகியைத் தொடர்புகொள்ளவும்.')}</p>
    </form>`
  bindLogin()
}

function shake(element) {
  element.classList.remove('shake')
  void element.offsetWidth
  element.classList.add('shake')
}

function bindLogin() {
  const login = document.querySelector('#login')
  const {credentials,liveUser,livePass,liveCode,liveOrigin,liveToken,useToken} = login.elements
  if (useToken) useToken.onclick = () => {
    credentials.hidden = credentials.disabled = !credentials.disabled
    document.querySelector('#tokenLabel').hidden = liveToken.disabled = !credentials.disabled
    useToken.textContent = credentials.disabled ? t('Use password and code','கடவுச்சொல் பயன்படுத்தவும்') : t('Use a test token','சோதனை டோக்கன் பயன்படுத்தவும்')
    const firstField = credentials.disabled ? liveToken : liveUser
    if (credentials.disabled) login.querySelector('.dev-options').open = true
    firstField.focus()
  }
  login.onsubmit = async event => {
    event.preventDefault()
    const button = login.querySelector('[type=submit]')
    button.disabled = true
    try {
      let token = credentials.disabled ? liveToken.value.trim() : undefined
      const api = apiAt(liveOrigin?.value,() => token)
      if (!credentials.disabled) {
        const body = {username:liveUser.value.trim(),password:livePass.value,code:liveCode.value}
        token = (await api.request('auth/login',{body})).token
      }
      const me = await api.request('me')
      if (!login.isConnected) return
      if (!me.permissions.includes('read')) {
        await api.request('session/logout',{body:{confirm:true},key:crypto.randomUUID()}).catch(() => {})
        throw Object.assign(Error(t('This is the officer app. Administrator accounts sign in on the administration page.','இது அலுவலர் செயலி. நிர்வாகி கணக்குகள் நிர்வாகப் பக்கத்தில் உள்நுழையவும்.')),{})
      }
      loginUsername = ''
      session = {api,me,uploads:new Map(),pending:new Map()}
      await refresh()
    } catch (error) {
      if (login.isConnected) {
        warn(problem(error))
        shake(login)
      }
    } finally {
      livePass.value = liveCode.value = ''
      if (liveToken) liveToken.value = ''
      button.disabled = false
    }
  }
}

// Bind asynchronous actions to the current view and its authenticated session.
function context(route,id,handlers,turn) {
  const active = session
  const {me,api,pending,uploads} = active
  const can = permission => me.permissions.includes(permission)
  function current() {
    if (session !== active || turn !== generation) throw new DOMException('View changed','AbortError')
  }
  async function get(path) {
    current()
    const result = await api.request(path)
    current()
    return result
  }
  async function all(path) {
    const rows = []
    let cursor
    do {
      const query = new URLSearchParams({limit:100})
      if (cursor) query.set('cursor',cursor)
      const page = await get(path + (path.includes('?') ? '&' : '?') + query)
      rows.push(...page.items)
      cursor = page.nextCursor
    } while (cursor)
    return rows
  }
  async function write(path,body,version) {
    current()
    const identity = JSON.stringify([path,body,version])
    const key = pending.get(identity) || crypto.randomUUID()
    pending.set(identity,key)
    try {
      const result = await api.request(path,{body,key,version})
      pending.delete(identity)
      current()
      return result
    } catch (error) {
      if (error.status && error.status < 500) pending.delete(identity)
      throw error
    }
  }
  async function upload(file,metadata) {
    if (!file?.size || file.size > 8388608) throw Error(t('Choose a non-empty file up to 8 MB.','8 MB வரை கோப்பைத் தேர்ந்தெடுக்கவும்.'))
    const hash = await crypto.subtle.digest('SHA-256',await file.arrayBuffer())
    const sha256 = Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2,'0')).join('')
    const body = {fileName:file.name,mime:file.type,...metadata,bytes:file.size,sha256}
    const name = JSON.stringify(body)
    let entry = uploads.get(name)
    if (!entry) {
      const artifact = await write('artifacts',body)
      entry = {id:artifact.id,keys:new Map()}
      uploads.set(name,entry)
    }
    current()
    const result = await api.upload(entry.id,file,(_,offset) => {
      current()
      if (!entry.keys.has(offset)) entry.keys.set(offset,crypto.randomUUID())
      return entry.keys.get(offset)
    })
    uploads.delete(name)
    current()
    return result
  }
  function bind(handler) {
    const key = String(handlers.size)
    handlers.set(key,handler)
    return key
  }
  const action = (text,handler,css='button') =>
    `<button type="button" class="${esc(css)}" data-action="${bind(handler)}">${esc(text)}</button>`
  const form = (inner,handler,submitText) =>
    `<form class="stack" data-form="${bind(handler)}">${inner}<button type="submit">${esc(submitText)}</button></form>`
  return {route,id,me,can,t,esc,money,date,label,link,action,form,get,all,write,upload,toast,
    refresh:() => { current(); return refresh() },
    go:(route,id) => {
      current()
      const hash = '#'+route+(id ? '/'+encodeURIComponent(id) : '')
      if (location.hash === hash) return refresh()
      location.hash = hash
    }}
}
const dockKeys = ['home','works','tasks','claims']
// Short names for the four dock items, so each fits its slot on a phone (the full titles stay in the top bar and the menu)
const dockNames = {home:['Home','முகப்பு'], works:['Works','பணிகள்'], tasks:['Inbox','பணிப்பட்டி'], claims:['Claims','பட்டியல்']}
const menuKeys = ['finance','planning','imports','reports','admin']
const bellIcon = 'M5 16h14l-2-4V9a5 5 0 0 0-10 0v3z M10 20h4 M12 2v2'
const menuIcon = 'M4 7h16 M4 12h16 M4 17h16'
const closeIcon = 'M6 6l12 12 M18 6L6 18'

function phoneShell(ctx,section,visible,en,ta) {
  const link = (key, name = pages[key]) => `<a href="#${key}" ${key===section?'aria-current="page"':''}>${icon(menu[key])}<span>${t(...name)}</span></a>`
  return `<div class="phone-stage"><div class="device">${hardwareKeys}<div class="display">
    <i class="island" aria-hidden="true"></i>
    <header id="bar">
      <div class="bar-title"><small>Kanniyakumari · KKH-35</small><strong>${t(en,ta)}</strong></div>
      ${visible('alerts') ? `<a class="ib" href="#alerts" aria-label="${t('Alerts','எச்சரிக்கைகள்')}" title="${t('Alerts','எச்சரிக்கைகள்')}">${icon(bellIcon)}</a>` : ''}
      <button type="button" class="ib" id="menuOpen" aria-haspopup="dialog" aria-controls="menuSheet" aria-label="${t('Menu','பட்டியல்')}">${icon(menuIcon)}</button>
    </header>
    <div class="warning" id="warning" role="alert" hidden></div>
    <div id="page" tabindex="-1" class="stack" aria-busy="true">${t('Loading…','ஏற்றுகிறது…')}</div>
    <nav id="dock" aria-label="${t('Main navigation','முதன்மை வழிசெலுத்தல்')}">${dockKeys.filter(visible).map(key => link(key, dockNames[key])).join('')}</nav>
    <i class="handle" aria-hidden="true"></i>
  </div></div></div>
  <dialog id="menuSheet" class="sheet" aria-labelledby="menuTitle">
    <div class="sheet-body">
      <div class="sheet-head"><h2 id="menuTitle">${t('Menu','பட்டியல்')}</h2>
        <button type="button" class="ib" data-close aria-label="${t('Close','மூடு')}">${icon(closeIcon)}</button></div>
      <nav class="sheet-links" aria-label="${t('More screens','மேலும் திரைகள்')}">${menuKeys.filter(visible).map(key => link(key)).join('')}</nav>
      <div class="sheet-actions">${language('sheet-btn')}<button type="button" class="sheet-btn" id="reload">${t('Refresh','புதுப்பி')}</button><button type="button" class="sheet-btn" id="logout">${t('Sign out','வெளியேறு')}</button></div>
    </div>
  </dialog>`
}

async function refresh() {
  if (!session) return signIn()
  const turn = ++generation
  const handlers = new Map()
  let [route,id=''] = location.hash.slice(1).split('/')
  if (!Object.hasOwn(pages,route)) route = 'home'
  if (!/^[\w-]*$/.test(id)) id = ''
  const ctx = context(route,id,handlers,turn)
  const visible = key => ctx.can('read')
    && (!pages[key][3] || pages[key][3].split(' ').some(ctx.can))
  const section = ({work:'works',task:'tasks',claim:'claims',import:'imports',measurements:'works',evidence:'works'})[route] || route
  const [en,ta,render] = pages[route]
  document.documentElement.lang = locale
  document.title = t(en,ta)+' · Kumari Works'
  callbacks = handlers
  clearIdentitySecrets(app)
  app.innerHTML = phoneShell(ctx,section,visible,en,ta)
  document.querySelector('[aria-current]')?.scrollIntoView({inline:'nearest',block:'nearest'})
  const page = document.querySelector('#page')
  try {
    if (!visible(route)) throw Object.assign(Error(),{status:403})
    let mount
    ctx.onMount = fn => { mount = fn }
    ctx.catalog = await ctx.get('catalog')
    const html = await render(ctx)
    if (turn === generation) {
      page.innerHTML = html
      mount?.()
      return page
    }
  } catch (error) {
    if (turn !== generation) return
    if (error.status === 401) return signIn(problem(error))
    page.innerHTML = ctx.action(t('Try again','மீண்டும் முயற்சி'),refresh,'secondary')
    warn(problem(error))
  } finally {
    page.removeAttribute('aria-busy')
  }
}
async function perform(element,handler) {
  const turn = generation
  if (element.disabled) return
  element.disabled = true
  document.querySelector('#warning').hidden = true
  try {
    await handler()
  } catch (error) {
    if (turn !== generation) return
    if (error.status === 401) return signIn(problem(error))
    if ([409,412].includes(error.status)) {
      await refresh()
      if (turn+1 !== generation) return
      warn(problem(error)+' · '+t('Reloaded current records. Review the latest state before resubmitting.','தற்போதைய விவரங்களைச் சரிபார்த்து மீண்டும் சமர்ப்பிக்கவும்.'))
    } else warn(problem(error))
  } finally {
    element.disabled = false
  }
}
app.addEventListener('click',event => {
  const sheet = document.querySelector('#menuSheet')
  if (sheet?.open && (event.target.closest('#menuSheet a') || event.target === sheet)) sheet.close()
  const button = event.target.closest('button')
  if (!button) return
  if (button.dataset.reveal) {
    const input = document.getElementById(button.dataset.reveal)
    const visible = input.type === 'password'
    input.type = visible ? 'text' : 'password'
    button.setAttribute('aria-pressed',String(visible))
    button.innerHTML = glyph(visible ? 'eyeOff' : 'eye',20)
    return
  }
  if (button.id === 'menuOpen') return document.querySelector('#menuSheet').showModal()
  if (button.hasAttribute('data-close')) return button.closest('dialog').close()
  if (button.id === 'language') {
    locale = t('ta','en')
    localStorage.setItem('kumari.language',locale)
    return refresh()
  }
  if (button.id === 'reload') return refresh()
  if (button.id === 'logout') {
    const api = session.api
    history.replaceState(null,'',location.pathname)
    signIn()
    api.request('session/logout',{body:{confirm:true},key:crypto.randomUUID()})
      .catch(() => { if (!session) warn(t('Signed out locally. Server revocation is unconfirmed.','சேவையக அமர்வு முடிவு உறுதியாகவில்லை.')) })
  }
  if (button.dataset.mode) return setMode(button.dataset.mode)
  if (button.dataset.action) perform(button,() => callbacks.get(button.dataset.action)(event))
})
app.addEventListener('submit',event => {
  const form = event.target
  if (!form.dataset.form) return
  event.preventDefault()
  perform(form.querySelector('[type=submit]'),() => callbacks.get(form.dataset.form)(new FormData(form),form))
})
document.querySelector('.skip').onclick = event => {
  event.preventDefault()
  document.querySelector('#page')?.focus()
}
window.addEventListener('hashchange', () => {
  enrolling = false
  window.scrollTo(0,0)
  refresh()
})
window.addEventListener('pagehide', () => {
  enrollmentCleanup?.()
  clearIdentitySecrets(app)
})
window.addEventListener('pageshow', event => {
  if (event.persisted) refresh()
})
signIn()