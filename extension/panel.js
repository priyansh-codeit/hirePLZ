const field = (id) => document.getElementById(id);
const keys = ['skills', 'name', 'email', 'phone'];
const { profile } = await chrome.storage.local.get('profile');
if (profile) {
  field('remember').checked = true;
  for (const key of keys) field(key).value = profile[key] || '';
}

async function savePreference() {
  if (field('remember').checked) {
    await chrome.storage.local.set({ profile: Object.fromEntries(keys.map((id) => [id, field(id).value])) });
  } else {
    await chrome.storage.local.remove('profile');
  }
}

async function activeTab() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!tab?.id || !tab.url?.startsWith('https://')) throw new Error('Open an HTTPS job posting and click the extension icon.');
  return tab;
}

const terms = (text) => (text.toLowerCase().match(/[a-z0-9+#.]+/g) || []).join(' ');
field('score').addEventListener('click', async () => {
  try {
    await savePreference();
    const tab = await activeTab();
    const skills = [...new Set(field('skills').value.split(/[,\n]/).map((value) => value.trim()).filter(Boolean))];
    if (!skills.length) throw new Error('Enter your skills first.');
    const [{ result: page }] = await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      func: () => ({ title: document.title, text: (document.querySelector('main')?.innerText || document.body.innerText).slice(0, 100000) })
    });
    const body = ' ' + terms(page.text) + ' ';
    const mentioned = skills.filter((skill) => terms(skill) && body.includes(' ' + terms(skill) + ' '));
    field('result').textContent = `${page.title}\n${mentioned.length} of ${skills.length} of your skills mentioned on the page.${mentioned.length ? '\n' + mentioned.join(', ') : ''}`;
  } catch (error) {
    field('result').textContent = error.message;
  }
});

function formFields(contacts, apply, expectedUrl) {
  if (location.href !== expectedUrl) return { changedPage: true, filled: [] };
  const options = {
    name: 'input[autocomplete="name"],input[name="full_name"],input[name="fullName"],input[name="name"]',
    email: 'input[autocomplete="email"],input[type="email"]',
    phone: 'input[autocomplete="tel"],input[type="tel"]'
  };
  const filled = [];
  for (const [key, selector] of Object.entries(options)) {
    if (!contacts[key]) continue;
    const candidates = Array.from(document.querySelectorAll(selector)).filter((input) =>
      input.form && !input.value && !input.disabled && !input.readOnly && input.getClientRects().length &&
      ['text', 'email', 'tel'].includes(input.type));
    if (candidates.length !== 1) continue;
    const input = candidates[0];
    if (apply) {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(input, contacts[key]);
      input.dispatchEvent(new Event('input', { bubbles: true }));
      input.dispatchEvent(new Event('change', { bubbles: true }));
    }
    filled.push(key);
  }
  return { changedPage: false, filled };
}

let review;
function clearReview() {
  review = null;
  field('review').hidden = true;
  field('confirm').hidden = true;
}
for (const key of keys) field(key).addEventListener('input', clearReview);
field('remember').addEventListener('change', () => savePreference().catch((error) => {
  field('status').textContent = error.message;
}));

field('fill').addEventListener('click', async () => {
  clearReview();
  try {
    await savePreference();
    const tab = await activeTab();
    const contacts = Object.fromEntries(keys.slice(1).map((id) => [id, field(id).value.trim()]));
    if (contacts.email && !field('email').checkValidity()) throw new Error('Enter a valid email.');
    const [{ result }] = await chrome.scripting.executeScript({
      target: { tabId: tab.id }, func: formFields, args: [contacts, false, tab.url]
    });
    if (result.changedPage) throw new Error('The page changed. Review it again.');
    if (!result.filled.length) throw new Error('No unambiguous empty contact fields found.');
    review = { tab, contacts: Object.fromEntries(result.filled.map((key) => [key, contacts[key]])) };
    field('review').textContent = 'Fields to fill on ' + new URL(tab.url).hostname + ': ' + result.filled.join(', ');
    field('review').hidden = false;
    field('confirm').hidden = false;
    field('status').textContent = '';
  } catch (error) {
    field('status').textContent = error.message;
  }
});

field('confirm').addEventListener('click', async () => {
  const approved = review;
  clearReview();
  if (!approved) return;
  try {
    const active = await activeTab();
    if (active.id !== approved.tab.id || active.url !== approved.tab.url) throw new Error('The page changed. Review it again.');
    const [{ result }] = await chrome.scripting.executeScript({
      target: { tabId: active.id }, func: formFields, args: [approved.contacts, true, active.url]
    });
    if (result.changedPage) throw new Error('The page changed. Review it again.');
    field('status').textContent = result.filled.length
      ? 'Filled: ' + result.filled.join(', ') + '. Check the page before submitting.'
      : 'No reviewed fields are available now.';
  } catch (error) {
    field('status').textContent = error.message;
  }
});
