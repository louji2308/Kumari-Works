// Shared pieces for the sign-in screens: line icons and floating-label fields.
const paths = {
  info:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 11v6m0-10v.4',
  eye:'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
  eyeOff:'M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12ZM15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0M4 4l16 16'
}

export const icon = (name,size = 22) => `<svg class="ico" aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[name]}"/></svg>`

// The label sits inside the empty field, and rises above the text once the field is focused or filled.
// The input comes before the label, so the CSS sibling selector can move the label.
// `attributes`, `hint` and `suffix` are markup written by the caller, never server text.
// The hint sits below the field box, so the label stays centred on the input itself.
export const floatField = ({id,label,type = 'text',attributes = '',hint = '',suffix = ''}) => `<div class="field-group">
  <div class="field">
    <input id="${id}" type="${type}" placeholder=" " ${attributes}>
    <label for="${id}">${label}</label>${suffix}
  </div>
  ${hint}
</div>`

export const passwordField = ({id,label,reveal,attributes,hint = ''}) => floatField({id,label,type:'password',attributes,hint,
  suffix:`<button type="button" class="reveal" data-reveal="${id}" aria-controls="${id}" aria-pressed="false" aria-label="${reveal}" title="${reveal}">${icon('eye',20)}</button>`})
