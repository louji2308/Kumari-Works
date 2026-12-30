import {kumari} from '/integration/client.mjs'
import {overview, register, detail} from './works.js'
import {render as workflow} from './workflow.js'
import {render as district} from './district.js'
import {render as imports} from './imports.js'

const app = document.querySelector('#app')
const notice = document.querySelector('#notice')
let locale = localStorage.getItem('kumari.language') === 'ta' ? 'ta' : 'en'
let session
let generation = 0
let callbacks = new Map()
let noticeTimer
let origin = 'http://127.0.0.1:8080'
const t = (en, ta) => locale === 'ta' && ta ? ta : en
const esc = value => String(value ?? '').replace(/[&<>"']/g, char =>
  ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[char]))
const tamilLabels = {
  eligible_unbilled:'பட்டியலிடத் தகுதி', verification_pending:'சரிபார்ப்பு நிலுவை',
  measurement_pending:'அளவீடு நிலுவை', not_due:'இன்னும் நேரம் உள்ளது', evidence_missing:'சான்று தேவை',
  uncertain:'உறுதியற்றது', covered:'பட்டியலிடப்பட்டது', reserved:'ஒதுக்கப்பட்டது', disputed:'சர்ச்சை',
  unsupported:'ஆதரிக்கப்படவில்லை', eligible_provisional:'தற்காலிகத் தகுதி', revision_required:'திருத்தம் தேவை',
  current:'நடப்பு', stale:'பழைய தரவு', missing:'முழுமையில்லை', degraded:'தடை', conflict:'முரண்பாடு',
  open:'திறந்தது', held:'நிறுத்தப்பட்டது', in_transit:'அனுப்பப்பட்டது', resolved:'தீர்க்கப்பட்டது',
  delivered:'வழங்கப்பட்டது', acknowledged:'பெறப்பட்டது', cancelled:'ரத்து செய்யப்பட்டது',
  draft:'வரைவு', submitted:'சமர்ப்பிக்கப்பட்டது', returned:'திருப்பப்பட்டது', approved:'அங்கீகரிக்கப்பட்டது',
  rejected:'நிராகரிக்கப்பட்டது', pending:'நிலுவை', accepted:'ஏற்கப்பட்டது', verified:'சரிபார்க்கப்பட்டது',
  measure:'அளவீடு', check:'சரிபார்ப்பு', quality:'தரம்', inspection:'கள ஆய்வு', review:'ஆய்வு',
  approve:'ஒப்புதல்', fix:'திருத்தம்', change:'மாற்றம்', sync:'ஒத்திசைவு', credit:'வரவு', reverse:'திருப்பம்',
  awaiting:'எதிர்பார்ப்பு', partial:'பகுதி', settled:'செலுத்தப்பட்டது', reopened:'மீண்டும் திறக்கப்பட்டது',
  reversal:'திரும்பப் பெறுதல்', instruction:'அறிவுறுத்தல்', tax:'வரி', failed:'தோல்வி', succeeded:'வெற்றி',
  queued:'வரிசையில்', published:'வெளியிடப்பட்டது', retired:'ஓய்வு', part:'பகுதி பட்டியல்',
  final:'இறுதிப் பட்டியல்', running:'தொடர்', single:'ஒற்றை', milestone:'மைல்கல்',
}
const label = value => t(String(value ?? '—').replaceAll('_', ' ').replace(/^./, c => c.toUpperCase()),
  Object.hasOwn(tamilLabels,value) ? tamilLabels[value] : undefined)
const date = value => value ? new Date(value).toLocaleString(t('en-IN','ta-IN'), {
  timeZone:'Asia/Kolkata',day:'numeric', month:'short', year:'numeric', hour:'2-digit', minute:'2-digit'
}) : '—'
const money = value => {
  if (!Number.isSafeInteger(value)) return '—'
  const absolute = Math.abs(value)
  const paise = absolute % 100
  return (value < 0 ? '−' : '') + '₹' + Math.floor(absolute / 100).toLocaleString('en-IN')
    + (paise ? '.' + String(paise).padStart(2, '0') : '')
}
const pages = {
  home: ['Overview','கண்ணோட்டம்',overview],
  works: ['Works register','பணிப் பதிவேடு',register],
  work: ['Work details','பணி விவரங்கள்',detail],
  tasks: ['Inbox','பணிப்பட்டி',workflow],
  task: ['Task details','பணி விவரம்',workflow],
  claims: ['Claims','பட்டியல்கள்',workflow],
  claim: ['Claim details','பட்டியல் விவரம்',workflow],
  alerts: ['Alerts','எச்சரிக்கைகள்',workflow],
  evidence: ['Evidence','சான்றுகள்',workflow],
  measurements: ['Measurements','அளவீடுகள்',workflow],
  imports: ['Data sources','தரவு மூலங்கள்',imports,'source_read'],
  import: ['Import review','இறக்குமதி ஆய்வு',imports,'source_read'],
  finance: ['Payments','பணப் பரிமாற்றம்',district,'finance test'],
  planning: ['Planning','திட்டமிடல்',district,'plan'],
  reports: ['Reports','அறிக்கைகள்',district,'audit export'],
  admin: ['Administration','நிர்வாகம்',district,'admin_read']
}
const menu = {
  home:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  works:'M3 6h7l2 2h9v12H3z M3 11h18',
  tasks:'M3 14l3-10h12l3 10v6H3z M3 14h6l1 2h4l1-2h6',
  claims:'M5 3h14v18H5z M9 8h6 M9 12h6 M9 16h3',
  alerts:'M5 16h14l-2-4V9a5 5 0 0 0-10 0v3z M10 20h4 M12 2v2',
  finance:'M3 7h18v12H3z M3 11h18 M7 15h3',
  planning:'M4 5h16v16H4z M8 3v4 M16 3v4 M4 10h16 M8 15l3 2 5-4',
  imports:'M4 6a8 3 0 1 0 16 0a8 3 0 1 0-16 0 M4 6v12a8 3 0 1 0 16 0V6 M4 12a8 3 0 1 0 16 0',
  reports:'M4 4v16h17 M9 15V9 M14 15V5 M19 15v-3',
  admin:'M4 7h6m4 0h6M4 17h10m4 0h2 M10 5h4v4h-4z M14 15h4v4h-4z'
}
const icon = path => `<svg aria-hidden="true" viewBox="0 0 24 24"><path d="${path}"/></svg>`
const brand = `<div class="brand"><i aria-hidden="true">K</i>Kumari Works</div>`
const language = () => `<button class="secondary compact" id="language" lang="${t('ta','en')}">${t('தமிழ்','English')}</button>`
const link = (route,id,text,css='button secondary') =>
  `<a href="#${esc(route)}${id ? '/'+encodeURIComponent(id) : ''}" class="${esc(css)}">${esc(text)}</a>`

function toast(message) {
  notice.textContent = message
  notice.hidden = false
  clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => notice.hidden = true, 4500)
}
function problem(error) {
  const message = error.status === 401 ? t('Sign-in failed or session expired.','உள்நுழைவு தோல்வி அல்லது அமர்வு முடிந்தது.')
    : error.status === 403 ? t('Your assignment does not allow this action.','இந்த செயலுக்கு அனுமதி இல்லை.')
    : error instanceof TypeError && /fetch|network/i.test(error.message)
      ? t('The API cannot be reached. Check the origin and connection.','சேவையக இணைப்பைச் சரிபார்க்கவும்.')
      : error.message
  return message + (error.requestId ? ' · '+error.requestId : '')
}
function warn(message) {
  const warning = document.querySelector('#warning')
  warning.textContent = message
  warning.hidden = false
  warning.scrollIntoView({block:'nearest'})
}
function signIn(message='') {
  generation++
  session = undefined
  callbacks.clear()
  notice.hidden = true
  document.documentElement.lang = locale
  document.title = 'Kumari Works'
  app.innerHTML = `<main id="page" class="login" tabindex="-1">
    <div class="intro">${brand}
      <div><div class="eyebrow">Kanniyakumari · KKH-35</div>
      <h1>${t('District works','மாவட்டப் பணிகள்')}</h1>
      <p>${t('Track field progress, review evidence and follow claims through payment.','பணி முன்னேற்றம், சான்றுகள் மற்றும் பணப்பட்டியல்களைக் கண்காணிக்கவும்.')}</p></div>
      <div class="landscape" aria-hidden="true"></div>
    </div>
    <section class="login-form"><div class="between"><h2>${t('Sign in','உள்நுழைக')}</h2>${language()}</div>
    <div class="warning" id="warning" role="alert" hidden></div>
    <form class="stack" id="login">
      <fieldset class="stack" id="credentials">
      <label>${t('Username','பயனர் பெயர்')}<input id="liveUser" autocomplete="username" required></label>
      <label>${t('Password','கடவுச்சொல்')}<input id="livePass" type="password" autocomplete="current-password" required></label>
      <label>${t('Authenticator code','அங்கீகாரக் குறியீடு')}<input id="liveCode" inputmode="numeric" pattern="[0-9]{6}" autocomplete="one-time-code" required></label>
      </fieldset>
      <label id="tokenLabel" hidden>${t('Test token','சோதனை டோக்கன்')}<input id="liveToken" type="password" autocomplete="off" disabled required></label>
      <label>${t('API origin','API முகவரி')}<input id="liveOrigin" type="url" required value="${esc(origin)}"></label>
      <button type="submit">${t('Sign in','உள்நுழைக')} →</button>
      <button id="useToken" type="button" class="secondary">${t('Use a test token','சோதனை டோக்கன் பயன்படுத்தவும்')}</button>
    </form></section></main>`
  if (message) warn(message)
  const login = document.querySelector('#login')
  const {credentials,liveUser,livePass,liveCode,liveOrigin,liveToken,useToken} = login.elements
  useToken.onclick = () => {
    credentials.hidden = credentials.disabled = !credentials.disabled
    document.querySelector('#tokenLabel').hidden = liveToken.disabled = !credentials.disabled
    useToken.textContent = credentials.disabled ? t('Use password and code','கடவுச்சொல் பயன்படுத்தவும்') : t('Use a test token','சோதனை டோக்கன் பயன்படுத்தவும்')
    const firstField = credentials.disabled ? liveToken : liveUser
    firstField.focus()
  }
  login.onsubmit = async event => {
    event.preventDefault()
    const button = login.querySelector('[type=submit]')
    button.disabled = true
    try {
      const target = new URL(liveOrigin.value)
      if (!['https:','http:'].includes(target.protocol) || target.origin !== liveOrigin.value.replace(/\/$/,''))
        throw Error(t('Enter only the API origin, including its port.','API முகவரி மற்றும் போர்ட் மட்டும் உள்ளிடவும்.'))
      origin = target.origin
      let token = liveToken.value.trim()
      const api = kumari(origin, () => token)
      if (!credentials.disabled) {
        const body = {username:liveUser.value.trim(),password:livePass.value,code:liveCode.value}
        token = (await api.request('auth/login',{body,key:crypto.randomUUID()})).token
      }
      const me = await api.request('me')
      if (!login.isConnected) return
      session = {api,me,uploads:new Map(),pending:new Map()}
      await refresh()
    } catch (error) {
      if (login.isConnected) warn(problem(error))
    } finally {
      livePass.value = liveCode.value = liveToken.value = ''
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
async function refresh() {
  if (!session) return signIn()
  const turn = ++generation
  const handlers = new Map()
  let [route,id=''] = location.hash.slice(1).split('/')
  if (!Object.hasOwn(pages,route)) route = 'home'
  if (!/^[\w-]*$/.test(id)) id = ''
  const ctx = context(route,id,handlers,turn)
  const visible = key => !pages[key][3] || pages[key][3].split(' ').some(ctx.can)
  const section = ({work:'works',task:'tasks',claim:'claims',import:'imports',measurements:'works',evidence:'works'})[route] || route
  const [en,ta,render] = pages[route]
  document.documentElement.lang = locale
  document.title = t(en,ta)+' · Kumari Works'
  callbacks = handlers
  app.innerHTML = `<div class="shell">
    <aside>${brand}<nav>${Object.keys(menu).filter(visible).map(key =>
      `<a href="#${key}" ${key===section?'aria-current="page"':''}>${icon(menu[key])}${t(...pages[key])}</a>`).join('')}</nav>
    <div class="identity"><strong>${esc(ctx.me.displayName)}</strong><small>${ctx.me.mode==='test'?t('Synthetic register','சோதனைத் தரவு'):t('Pilot','முன்னோட்டம்')}</small></div></aside>
    <main><header><div><span class="eyebrow">Kanniyakumari · KKH-35</span><h1>${t(en,ta)}</h1></div>
      <div class="row">${language()}<button id="reload" class="secondary compact" title="${t('Refresh','புதுப்பி')}" aria-label="${t('Refresh','புதுப்பி')}">↻</button>
      <button id="logout" class="secondary compact">${t('Sign out','வெளியேறு')}</button></div></header>
      <div class="warning" id="warning" role="alert" hidden></div>
      <div id="page" tabindex="-1" class="stack" aria-busy="true">${t('Loading…','ஏற்றுகிறது…')}</div>
    </main></div>`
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
  const button = event.target.closest('button')
  if (!button) return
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
  window.scrollTo(0,0)
  refresh()
})
signIn()
