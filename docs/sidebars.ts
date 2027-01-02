import type {SidebarsConfig} from '@docusaurus/plugin-content-docs';

// One sidebar, written by hand: a new page goes into the section its reader looks in. The llms.txt plugin in
// docusaurus.config.ts lists the pages in this order.
const sidebars: SidebarsConfig = {
  docs: [
    {type: 'doc', id: 'index', label: 'Home'},
    {
      type: 'category',
      label: 'Get started',
      collapsed: false,
      items: [
        'get-started/what-is-hisar',
        'get-started/create-your-account',
        'get-started/install',
        'get-started/move-from-another-manager',
        'get-started/first-ten-minutes',
      ],
    },
    {
      type: 'category',
      label: 'Everyday use',
      items: [
        'everyday/save-and-fill-passwords',
        'everyday/passkeys',
        'everyday/one-time-codes',
        'everyday/items',
        'everyday/attachments',
        'everyday/password-health',
        'everyday/recently-deleted-and-history',
        'everyday/share-a-vault',
        'everyday/share-links',
        'everyday/organizations',
        'everyday/approve-on-iphone',
        'everyday/lock-and-unlock',
        'everyday/recovery',
      ],
    },
    {
      type: 'category',
      label: 'SSH and Git',
      items: ['ssh-and-git/ssh-agent', 'ssh-and-git/sign-git-commits', 'ssh-and-git/ssh-certificates', 'ssh-and-git/security-key-ssh-keys'],
    },
    {
      type: 'category',
      label: 'Developers and agents',
      items: [
        'developers/cli',
        'developers/secrets-in-commands',
        'developers/ci-and-service-accounts',
        'developers/coding-agents',
        'developers/agent-sign-in',
        'developers/raycast',
        'developers/cli-reference',
        'developers/build-with-ai-tools',
      ],
    },
    {
      type: 'category',
      label: 'Self-host',
      items: [
        'self-host/hosted-or-self-hosted',
        'self-host/install',
        'self-host/configuration',
        'self-host/email',
        'self-host/push-notifications',
        'self-host/admin-dashboard',
        'self-host/backups',
        'self-host/hardening',
      ],
    },
    {
      type: 'category',
      label: 'Security',
      items: [
        'security/how-hisar-protects-your-data',
        'security/threat-model',
        'security/cryptography',
        'security/accounts',
        'security/recovery',
        'security/sync',
        'security/server',
        {
          type: 'category',
          label: 'Features in depth',
          items: [
            'security/items',
            'security/sharing',
            'security/organizations',
            'security/service-accounts',
            'security/ssh-agent',
            'security/passkeys',
            'security/phone-approvals',
            'security/import-and-export',
          ],
        },
        {
          type: 'category',
          label: 'Apps and agents in depth',
          items: [
            'security/desktop-app',
            'security/browser-extension',
            'security/iphone-app',
            'security/cli',
            'security/coding-agents',
            'security/agent-sign-in',
          ],
        },
        'security/decisions',
        'security/vulnerability-disclosure',
        'security/audits-and-incidents',
      ],
    },
    {
      type: 'category',
      label: 'Contribute',
      collapsed: true,
      items: [
        'contribute/build-from-source',
        'contribute/tests',
        'contribute/ci-and-releases',
        {
          type: 'category',
          label: 'App internals',
          items: [
            {type: 'doc', id: 'contribute/internals/desktop-app', label: 'Mac and Linux app'},
            {type: 'doc', id: 'contribute/internals/iphone-app', label: 'iPhone app'},
            {type: 'doc', id: 'contribute/internals/browser-extension', label: 'Browser extension'},
          ],
        },
        'contribute/copy',
        'contribute/logo',
        'contribute/store-submissions',
      ],
    },
    {type: 'link', label: 'Changelog', href: 'https://github.com/tosunlab/hisar/releases'},
  ],
};

export default sidebars;
