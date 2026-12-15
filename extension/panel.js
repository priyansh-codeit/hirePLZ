const status = document.querySelector('#status');
const form = document.querySelector('#profile');
let profile = (await chrome.storage.local.get('profile')).profile || {};
for (const name of ['name', 'email', 'skills']) form.elements[name].value = profile[name] || '';

async function currentTab() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  if (!tab?.id || !/^https?:/.test(tab.url || ''))
    throw new Error('Open a regular webpage and click the HirePLZ toolbar icon to grant access.');
  return tab;
}

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  profile = Object.fromEntries(new FormData(form));
  await chrome.storage.local.set({ profile });
  status.textContent = 'Profile saved on this browser.';
});

document.querySelector('#read').addEventListener('click', async () => {
  const posting = document.querySelector('#posting');
  posting.hidden = true;
  try {
    const tab = await currentTab();
    const [{ result }] = await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      func: () => {
        const main = document.querySelector('main, article, [role="main"]') || document.body;
        return {
          title: main.querySelector('h1')?.textContent?.trim() || document.title,
          text: main.innerText.slice(0, 40000),
        };
      },
    });
    const skills = [
      ...new Set(
        (profile.skills || '')
          .split(',')
          .map((skill) => skill.trim().toLowerCase())
          .filter(Boolean),
      ),
    ];
    const matched = skills.filter((skill) => {
      const escaped = Array.from(skill, (char) =>
        '\\^$.*+?()[]{}|'.includes(char) ? '\\' + char : char,
      ).join('');
      return new RegExp('(^|[^a-z0-9])' + escaped + '($|[^a-z0-9])', 'i').test(result.text);
    });
    document.querySelector('#title').textContent = result.title;
    document.querySelector('#host').textContent = new URL(tab.url).hostname;
    document.querySelector('#score').textContent = skills.length
      ? matched.length + ' of ' + skills.length + ' profile skills mentioned'
      : 'Add skills to compare them with this posting.';
    document.querySelector('#matched').textContent = matched.join(' · ');
    posting.hidden = false;
    status.textContent = 'Posting read.';
  } catch (error) {
    status.textContent = error.message;
  }
});

document.querySelector('#fill').addEventListener('click', async () => {
  try {
    if (!profile.name && !profile.email) throw new Error('Save your contact information first.');
    const tab = await currentTab();
    const [{ result }] = await chrome.scripting.executeScript({
      target: { tabId: tab.id },
      args: [{ name: profile.name || '', email: profile.email || '' }],
      func: ({ name, email }) => {
        const groups = [
          [name, 'input[autocomplete="name"], input[name="fullName"], input[name="full_name"]'],
          [email, 'input[type="email"], input[autocomplete="email"]'],
        ];
        let count = 0;
        for (const [value, selector] of groups) {
          const field = Array.from(document.querySelectorAll(selector)).find(
            (input) =>
              value &&
              ['text', 'email'].includes(input.type) &&
              !input.value &&
              !input.readOnly &&
              !input.disabled &&
              input.getClientRects().length,
          );
          if (!field) continue;
          const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
          setter.call(field, value);
          field.dispatchEvent(new Event('input', { bubbles: true }));
          field.dispatchEvent(new Event('change', { bubbles: true }));
          count++;
        }
        return count;
      },
    });
    status.textContent = result
      ? 'Filled ' + result + ' field(s). Review them on the page.'
      : 'No matching empty fields were found.';
  } catch (error) {
    status.textContent = error.message;
  }
});
