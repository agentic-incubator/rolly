// What the set-up screens say when asked: the icons and the help for each setting.
// Words and shapes only, so admin.js can stay about behaviour.
'use strict';
window.ROLLY_SETUP = {
  icons: {
    rolodex: 'M4 6h16M4 12h10M4 18h13',
    invite: 'M3 6h18v12H3zM3 7l9 7 9-7',
    search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14M21 21l-5-5',
    fields: 'M4 5h16v14H4zM4 10h16M10 10v9',
    lists: 'M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01',
    views: 'M3 5h18l-7 8v6l-4-2v-4z',
    agents: 'M5 8h14v11H5zM12 4v4M9 13h.01M15 13h.01',
    file: 'M6 3h8l4 4v14H6zM12 11v6M9 14l3 3 3-3',
    hunter: 'M12 3v4M12 17v4M3 12h4M17 12h4M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8',
    info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18M12 11v5M12 8h.01',
    none: 'M4 4l16 16M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12',
    read: 'M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12zM12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6',
    write: 'M4 20l4-1L19 8l-3-3L5 16z',
  },

  // The screens that hold rolly's settings, each in groups. A setting that is not named here shows
  // on the first of them, so a new one is never lost.
  screens: {
    rolodex: {title: 'Name and list', lead: 'What the rolodex is called and how its list behaves.', groups: [['title', 'description'], ['list_page_size', 'cold_after_days']]},
    invite: {title: 'Newsletter invite', lead: 'rolly writes the message and you send it. The preview changes as you type.', groups: [['owner_name', 'newsletter_name', 'signup_url', 'invite_template']]},
    search: {title: 'Meaning search', lead: 'Find people by what you mean, using a model that runs on this computer. Choose Off to keep it off.', groups: [['meaning_model', 'meaning_url']]},
    hunter: {title: 'Hunter', lead: 'Fill gaps about people with Hunter.io, a paid service. Off unless you turn it on.', advanced: 1,
      groups: [['hunter_max_credits', 'hunter_miss_days'], ['hunter_retries', 'hunter_first_wait', 'hunter_longest_wait', 'hunter_timeout', 'hunter_rate', 'hunter_pause_after']]},
  },

  // For each setting: the line under its box, and what the help panel adds to rolly's own words.
  settings: {
    title: {effect: 'Shows at the top of the rolodex and names the Excel file.', where: 'The heading of the main page, and the name of a downloaded Excel file.', tip: 'A short name reads best.'},
    description: {effect: 'The line under the title.', where: 'Under the heading of the main page.', tip: 'One or two sentences is plenty.'},
    list_page_size: {effect: 'The list shows this many, then a "Show more" button.', where: 'The list on the main page.', tip: 'A smaller number opens faster.'},
    cold_after_days: {effect: 'How long with nothing logged before a warm contact is "going cold".', where: 'The pattern reports, under "going cold".', tip: '90 days is about three months.'},
    owner_name: {effect: 'Signs the invite.', where: 'Wherever the wording says {owner_name}.', tip: 'A first name is enough.'},
    newsletter_name: {effect: 'Named in the invite.', where: 'Wherever the wording says {newsletter_name}, and on a person\u2019s card.', tip: 'Write it the way readers will see it.'},
    signup_url: {effect: 'Where the invite sends people.', where: 'Wherever the wording says {signup_url}.', tip: 'Open the link once to check it works.'},
    invite_template: {effect: 'The buttons add a detail that changes for each person.', where: 'On a person\u2019s card, when they are ready to be invited. rolly never sends it.', tip: 'Text in [brackets] is a reminder for you to write something personal before you send.'},
    meaning_model: {effect: 'The list holds what your model server already has. rolly never downloads one.', where: 'Patterns, under "Find by meaning".', tip: 'After changing it, make the index again from that screen.'},
    hunter_max_credits: {effect: 'A run never goes past this.', where: 'When rolly fills gaps.', tip: 'The free plan gives 50 a month.'},
    hunter_miss_days: {effect: 'Stops you paying twice to hear nothing.', where: 'When rolly fills gaps.', tip: '90 days is about three months.'},
    hunter_retries: {effect: '0 means try once only.', where: 'When the network or Hunter is busy.', tip: 'The default suits most.'},
    hunter_first_wait: {effect: 'Doubles after each try.', where: 'When rolly tries again.', tip: 'The default suits most.'},
    hunter_longest_wait: {effect: 'The ceiling for the doubling.', where: 'When rolly tries again.', tip: 'The default suits most.'},
    hunter_timeout: {effect: 'For one try.', where: 'When Hunter is slow.', tip: 'The default suits most.'},
    hunter_rate: {effect: 'Hunter allows up to 15.', where: 'When rolly fills many people.', tip: 'Slower is kinder.'},
    hunter_pause_after: {effect: 'You can resume it.', where: 'When rolly fills many people.', tip: 'The default suits most.'},
    meaning_url: {effect: 'Must be an address on this computer.', where: 'Nowhere you see: rolly uses it to reach the model.', tip: 'If you use Ollama, leave it as it is.'},
  },

  // The parts that change for each person, by what they stand for.
  placeholders: [['first_name', 'Their first name'], ['where', 'Where you met'], ['hint', 'Last thing you logged'], ['owner_name', 'Your name'], ['newsletter_name', 'Newsletter name'], ['signup_url', 'Sign-up link']],

  // How rolly's own fields are grouped on the Fields screen. One not named here shows under "Other".
  fieldGroups: [
    ['Who they are', ['name', 'company', 'role', 'location', 'staff_group']],
    ['How to reach them', ['emails', 'phones', 'chat_handle', 'links', 'other_emails']],
    ['Your relationship', ['closeness', 'status', 'channels', 'note']],
    ['Where it came from', ['evidence', 'merge_notes', 'evidence_level', 'on_linkedin', 'linkedin_connected_on', 'linkedin_headline', 'linkedin_about']],
  ],
};
