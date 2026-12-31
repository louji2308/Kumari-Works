// Administration page: desktop. Identity administrators manage officer accounts. Data operators and publishers manage
// data integration. Officers use the phone app at index.html.
import { kumari } from '/integration/client.mjs'
import { renderOfficers, enrollmentMarkup, bindEnrollment, clearIdentitySecrets, developmentOrigin } from './identity.js'
import { renderData, renderImport } from './datasources.js'
import { icon as glyph, floatField, passwordField } from './ui.js'

// Accounts that may open this page: identity administrators, and data operators or publishers.
const administrationPermissions = ['identity_admin', 'ingest', 'publish', 'source_read']

const app = document.querySelector('#app')
const notice = document.querySelector('#notice')
const development = developmentOrigin(location)
const origin = development ? 'http://127.0.0.1:8080' : location.origin
let locale = localStorage.getItem('kumari.language') === 'ta' ? 'ta' : 'en'
let session
let generation = 0
let callbacks = new Map()
let mode = 'signin'
let loginUsername = ''
let enrollmentCleanup
let noticeTimer
const t = (en, ta) => locale === 'ta' && ta ? ta : en
const esc = value => String(value ?? '').replace(/[&<>"']/g, char =>
    ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[char]))
const label = value => t(String(value ?? '—').replaceAll('_', ' ').replace(/^./, c => c.toUpperCase()))
const date = value => value ? new Date(value).toLocaleString(t('en-IN', 'ta-IN'), {
    timeZone: 'Asia/Kolkata',
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit'
}) : '—'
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
        error.message
    return message + (error.requestId ? ' · ' + error.requestId : '')
}

const officerIcon = 'M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8z M4 21v-2a5 5 0 0 1 5-5h6a5 5 0 0 1 5 5v2z'
const svg = path => `<svg aria-hidden="true" viewBox="0 0 24 24"><path d="${path}"/></svg>`

function warn(message) {
    const warning = document.querySelector('#warning')
    if (!warning) return
    warning.textContent = message
    warning.hidden = !message
    if (message) warning.scrollIntoView({ block: 'nearest' })
}

function toast(message) {
    notice.textContent = message
    notice.hidden = false
    clearTimeout(noticeTimer)
    noticeTimer = setTimeout(() => notice.hidden = true, 4500)
}

function shake(element) {
    element.classList.remove('shake')
    void element.offsetWidth
    element.classList.add('shake')
}

function signIn(message = '') {
    session = undefined
    generation++
    callbacks = new Map()
    enrollmentCleanup?.()
    enrollmentCleanup = undefined
    clearIdentitySecrets(app)
    document.documentElement.lang = locale
    document.title = t('Administrator sign-in', 'நிர்வாகி உள்நுழைவு') + ' · Kumari Works'
    app.innerHTML = `<div class="stage"><main id="page" class="auth" tabindex="-1">
    <section class="card">
      <aside class="showcase">
        <button type="button" id="language" class="lang-pill" lang="${t('ta','en')}">${t('தமிழ்','English')}</button>
        <div class="showcase-copy">
          <img class="emblem" src="/images/tamil-nadu-emblem.png" width="52" height="52" alt="${t('Tamil Nadu Government emblem','தமிழ்நாடு அரசு சின்னம்')}">
          <p class="showcase-title">${t('Administer officer accounts, invitations and access for Kanniyakumari district.','கன்னியாகுமரி மாவட்ட அலுவலர் கணக்குகள், அழைப்புகள் மற்றும் அணுகலை நிர்வகிக்கவும்.')}</p>
        </div>
      </aside>
      <div class="auth-panel">
        <div class="switch" data-active="${mode}">
          <span class="switch-thumb" aria-hidden="true"></span>
          <button type="button" class="switch-option" data-mode="signin" aria-pressed="${String(mode === 'signin')}">${t('Sign in','உள்நுழைக')}</button>
          <button type="button" class="switch-option" data-mode="setup" aria-pressed="${String(mode === 'setup')}">${t('Set up account','கணக்கை அமைக்கவும்')}</button>
        </div>
        <div class="warning" id="warning" role="alert" hidden></div>
        <div class="auth-body" id="authBody"></div>
      </div>
    </section>
  </main></div>`
    warn(message)
    renderBody()
}

function setMode(next) {
    if (mode === next) return
    mode = next
    document.querySelector('.switch').dataset.active = next
    document.querySelectorAll('[data-mode]').forEach(option =>
        option.setAttribute('aria-pressed', String(option.dataset.mode === next)))
    warn('')
    renderBody()
}

function renderBody() {
    const body = document.querySelector('#authBody')
    enrollmentCleanup?.()
    enrollmentCleanup = undefined
    clearIdentitySecrets(app)
    if (mode === 'setup') {
        body.innerHTML = `<h1>${t('Set up your account','உங்கள் கணக்கை அமைக்கவும்')}</h1>
      <p class="lead">${t('Use the invitation code from your identity administrator.','உங்கள் அடையாள நிர்வாகியிடமிருந்து பெற்ற அழைப்புக் குறியீட்டைப் பயன்படுத்தவும்.')}</p>
      ${enrollmentMarkup(t)}`
        enrollmentCleanup = bindEnrollment({
            container: body.querySelector('[data-enrollment]'),
            t,
            date,
            api: () => kumari(origin),
            problem,
            warn,
            onComplete(user) {
                loginUsername = user ?? ''
                mode = 'signin'
                signIn()
                toast(t('Account set up. Sign in with your authenticator.', 'கணக்கு அமைக்கப்பட்டது. அங்கீகாரச் செயலியுடன் உள்நுழையவும்.'))
                document.querySelector('#liveUser')?.focus()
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
      <p class="foot">${t('Need to reset your password or authenticator? Contact your identity administrator.','கடவுச்சொல் அல்லது அங்கீகாரச் செயலியை மீட்டமைக்க உங்கள் அடையாள நிர்வாகியைத் தொடர்புகொள்ளவும்.')}</p>
    </form>`
  bindLogin()
}

function bindLogin() {
  const login = document.querySelector('#login')
  const {liveUser, livePass, liveCode} = login.elements
  login.onsubmit = async event => {
    event.preventDefault()
    const button = login.querySelector('[type=submit]')
    button.disabled = true
    let api
    try {
      let token
      api = kumari(origin, () => token)
      token = (await api.request('auth/login', {body:{username:liveUser.value.trim(), password:livePass.value, code:liveCode.value}})).token
      const me = await api.request('me')
      if (!login.isConnected) return
      if (!administrationPermissions.some(permission => me.permissions.includes(permission))) {
        await api.request('session/logout', {body:{confirm:true}, key:crypto.randomUUID()}).catch(() => {})
        throw Object.assign(Error(t('This account cannot administer Kumari Works. Use the officer app.','இந்தக் கணக்கால் Kumari Works ஐ நிர்வகிக்க முடியாது. அலுவலர் செயலியைப் பயன்படுத்தவும்.')), {})
      }
      loginUsername = ''
      session = {api, me, pending:new Map()}
      await refresh()
    } catch (error) {
      if (login.isConnected) {
        warn(problem(error))
        shake(login)
      }
    } finally {
      livePass.value = liveCode.value = ''
      button.disabled = false
    }
  }
}

function context(handlers) {
  const {me, api, pending} = session
  const bind = handler => {
    const key = String(handlers.size)
    handlers.set(key, handler)
    return key
  }
  const action = (text, handler, css = 'button') =>
    `<button type="button" class="${esc(css)}" data-action="${bind(handler)}">${esc(text)}</button>`
  const form = (inner, handler, submitText) =>
    `<form class="stack" data-form="${bind(handler)}">${inner}<button type="submit">${esc(submitText)}</button></form>`
  async function get(path) {
    return api.request(path)
  }
  async function all(path) {
    const rows = []
    let cursor
    do {
      const query = new URLSearchParams({limit:100})
      if (cursor) query.set('cursor', cursor)
      const page = await get(path + (path.includes('?') ? '&' : '?') + query)
      rows.push(...page.items)
      cursor = page.nextCursor
    } while (cursor)
    return rows
  }
  async function write(path, body, version) {
    const identity = JSON.stringify([path, body, version])
    const key = pending.get(identity) || crypto.randomUUID()
    pending.set(identity, key)
    try {
      const result = await api.request(path, {body, key, version})
      pending.delete(identity)
      return result
    } catch (error) {
      if (error.status && error.status < 500) pending.delete(identity)
      throw error
    }
  }
  const can = permission => me.permissions.includes(permission)
  const link = (route, id, text) => `<a href="#${esc(route)}${id ? '/' + encodeURIComponent(id) : ''}">${esc(text)}</a>`
  const go = (route, id) => {
    location.hash = '#' + route + (id ? '/' + encodeURIComponent(id) : '')
  }
  // Same upload contract as the officer app: a reserved artifact, then exact-offset chunks with stable keys.
  async function upload(file, metadata) {
    if (!file?.size || file.size > 8388608) throw Error(t('Choose a non-empty file up to 8 MB.', '8 MB வரை கோப்பைத் தேர்ந்தெடுக்கவும்.'))
    const hash = await crypto.subtle.digest('SHA-256', await file.arrayBuffer())
    const sha256 = Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2, '0')).join('')
    const artifact = await write('artifacts', {fileName: file.name, mime: file.type, ...metadata, bytes: file.size, sha256})
    const keys = new Map()
    await api.upload(artifact.id, file, (_, offset) => {
      if (!keys.has(offset)) keys.set(offset, crypto.randomUUID())
      return keys.get(offset)
    })
    return artifact
  }
  return {me, t, esc, date, label, money, action, form, get, all, write, upload, link, go, can, toast, refresh}
}

// Money in exact rupees and paise, the same format as the officer app.
const money = value => {
  if (!Number.isSafeInteger(value)) return '—'
  const absolute = Math.abs(value)
  const paise = absolute % 100
  return (value < 0 ? '−' : '') + '₹' + Math.floor(absolute / 100).toLocaleString('en-IN') +
    (paise ? '.' + String(paise).padStart(2, '0') : '')
}
const dataIcon = 'M4 6a8 3 0 1 0 16 0a8 3 0 1 0-16 0 M4 6v12a8 3 0 1 0 16 0V6 M4 12a8 3 0 1 0 16 0'

async function refresh() {
  if (!session) return signIn()
  const turn = ++generation
  const handlers = new Map()
  callbacks = handlers
  const ctx = context(handlers)
  const {me} = session
  // The route picks the section. Identity administration is limited to identity administrators.
  const [section, id = ''] = location.hash.slice(1).split('/')
  const canIdentity = me.permissions.includes('identity_admin')
  const current = section === 'data' || section === 'import' || !canIdentity ? 'data' : 'officers'
  const title = current === 'data' ? t('Data integration','தரவு ஒருங்கிணைப்பு') : t('Officer accounts','அலுவலர் கணக்குகள்')
  const sections = [
    canIdentity && ['officers', t('Officer accounts','அலுவலர் கணக்குகள்'), officerIcon],
    ['data', t('Data integration','தரவு ஒருங்கிணைப்பு'), dataIcon]
  ].filter(Boolean)
  document.documentElement.lang = locale
  document.title = title + ' · Kumari Works Admin'
  app.innerHTML = `<div class="shell">
    <aside><div class="brand"><i aria-hidden="true">K</i>Kumari Works</div>
      <nav>${sections.map(([key, name, path]) => `<a href="#${key}"${key === current ? ' aria-current="page"' : ''}>${svg(path)}${name}</a>`).join('')}</nav>
      <div class="identity"><strong>${esc(me.displayName)}</strong><small>${t('Administrator','நிர்வாகி')}</small></div></aside>
    <main><header><div><span class="eyebrow">Kanniyakumari · KKH-35</span><h1>${title}</h1></div>
      <div class="row"><button type="button" class="secondary compact" id="language" lang="${t('ta','en')}">${t('தமிழ்','English')}</button>
      <button type="button" id="reload" class="secondary compact" title="${t('Refresh','புதுப்பி')}" aria-label="${t('Refresh','புதுப்பி')}">↻</button>
      <button type="button" id="logout" class="secondary compact">${t('Sign out','வெளியேறு')}</button></div></header>
      <div class="warning" id="warning" role="alert" hidden></div>
      <div id="page" tabindex="-1" class="stack" aria-busy="true">${t('Loading…','ஏற்றுகிறது…')}</div>
    </main></div>`
  const page = document.querySelector('#page')
  try {
    const html = current === 'data'
      ? (section === 'import' ? await renderImport(ctx, id) : await renderData(ctx))
      : await renderOfficers(ctx)
    if (turn !== generation) return
    page.innerHTML = html
    return page
  } catch (error) {
    if (turn !== generation) return
    if (error.status === 401) return signIn(problem(error))
    page.innerHTML = ctx.action(t('Try again','மீண்டும் முயற்சி'), refresh, 'secondary')
    warn(problem(error))
  } finally {
    page.removeAttribute('aria-busy')
  }
}

async function perform(element, handler) {
  const turn = generation
  if (element.disabled) return
  element.disabled = true
  warn('')
  try {
    await handler()
  } catch (error) {
    if (turn !== generation) return
    if (error.status === 401) return signIn(problem(error))
    if ([409, 412].includes(error.status)) {
      await refresh()
      if (turn + 1 !== generation) return
      warn(problem(error) + ' · ' + t('Reloaded current records. Review the latest state before resubmitting.','தற்போதைய விவரங்களைச் சரிபார்த்து மீண்டும் சமர்ப்பிக்கவும்.'))
    } else warn(problem(error))
  } finally {
    element.disabled = false
  }
}

app.addEventListener('click', event => {
  const button = event.target.closest('button')
  if (!button) return
  if (button.dataset.reveal) {
    const input = document.getElementById(button.dataset.reveal)
    const visible = input.type === 'password'
    input.type = visible ? 'text' : 'password'
    button.setAttribute('aria-pressed', String(visible))
    button.innerHTML = glyph(visible ? 'eyeOff' : 'eye', 20)
    return
  }
  if (button.dataset.mode) return setMode(button.dataset.mode)
  if (button.id === 'language') {
    locale = t('ta', 'en')
    localStorage.setItem('kumari.language', locale)
    loginUsername = document.querySelector('#liveUser')?.value ?? loginUsername
    return session ? refresh() : signIn()
  }
  if (button.id === 'reload') return refresh()
  if (button.id === 'logout') {
    const api = session.api
    signIn()
    api.request('session/logout', {body:{confirm:true}, key:crypto.randomUUID()})
      .catch(() => warn(t('Signed out locally. Server revocation is unconfirmed.','சேவையக அமர்வு முடிவு உறுதியாகவில்லை.')))
    return
  }
  if (button.dataset.action) perform(button, () => callbacks.get(button.dataset.action)(event))
})
app.addEventListener('submit', event => {
  const form = event.target
  if (!form.dataset.form) return
  event.preventDefault()
  perform(form.querySelector('[type=submit]'), () => callbacks.get(form.dataset.form)(new FormData(form), form))
})
window.addEventListener('hashchange', () => {
  if (session) refresh()
})
window.addEventListener('pagehide', () => {
  enrollmentCleanup?.()
  clearIdentitySecrets(app)
})

signIn()