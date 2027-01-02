import {writeFile} from 'node:fs/promises';
import {join} from 'node:path';
import {themes as prismThemes} from 'prism-react-renderer';
import type {Config, Plugin} from '@docusaurus/types';
import type * as Preset from '@docusaurus/preset-classic';
import type {LoadedContent} from '@docusaurus/plugin-content-docs';

const repository = 'https://github.com/tosunlab/hisar';
const siteURL = 'https://docs.tryhisar.com';

type SidebarItem = LoadedContent['loadedVersions'][number]['sidebars'][string][number];

// llmsTxtPlugin writes build/llms.txt (https://llmstxt.org): every page in sidebar order with its description, one
// section per top-level sidebar category, so assistants can find the page they need.
function llmsTxtPlugin(): Plugin {
  let text = '';
  return {
    name: 'hisar-llms-txt',
    async allContentLoaded({allContent}) {
      const docsContent = allContent['docusaurus-plugin-content-docs']?.default as LoadedContent | undefined;
      const version = docsContent?.loadedVersions[0];
      if (!version) {
        throw new Error('llms.txt: no docs were loaded');
      }
      const docsByID = new Map(version.docs.map((doc) => [doc.id, doc]));
      const listed = new Set<string>();
      const describe = (id: string) => {
        const doc = docsByID.get(id);
        if (!doc) {
          throw new Error(`llms.txt: the sidebar names ${id}, which is not a page`);
        }
        listed.add(id);
        // Pages are served as <path>/index.html (trailingSlash), so their URLs end with a slash.
        const permalink = doc.permalink.endsWith('/') ? doc.permalink : `${doc.permalink}/`;
        return `- [${doc.title}](${siteURL}${permalink})${doc.description ? `: ${doc.description}` : ''}`;
      };
      const flatten = (items: SidebarItem[]): string[] =>
        items.flatMap((item) => {
          if (item.type === 'doc' || item.type === 'ref') return [describe(item.id)];
          if (item.type === 'category') return flatten(item.items);
          return [];
        });
      const lines = [
        '# Hisar',
        '',
        '> Hisar is an end-to-end encrypted password, SSH-key and secrets manager for developers: apps for the Mac, Linux, the iPhone and the browser, the hisar command-line tool with an MCP server for coding agents, and a self-hostable server.',
        '',
      ];
      for (const item of version.sidebars.docs ?? []) {
        if (item.type === 'category') {
          lines.push(`## ${item.label}`, '', ...flatten(item.items), '');
        } else if (item.type === 'doc') {
          lines.push(describe(item.id), '');
        }
      }
      const unlisted = version.docs.filter((doc) => !listed.has(doc.id)).map((doc) => doc.id);
      if (unlisted.length > 0) {
        throw new Error(`llms.txt: pages missing from sidebars.ts: ${unlisted.join(', ')}`);
      }
      text = lines.join('\n');
    },
    async postBuild({outDir}) {
      await writeFile(join(outDir, 'llms.txt'), text);
    },
  };
}

const config: Config = {
  title: 'Hisar',
  tagline: 'End-to-end encrypted password, SSH-key and secrets manager for developers',
  favicon: 'img/favicon.svg',

  future: {
    v4: true,
  },

  url: siteURL,
  baseUrl: '/',
  // Every page is <path>/index.html and is linked with the slash, so nginx serves it without rewrites or redirects.
  trailingSlash: true,

  organizationName: 'tosunlab',
  projectName: 'hisar',

  onBrokenLinks: 'throw',
  onBrokenAnchors: 'throw',
  markdown: {
    format: 'detect',
    hooks: {
      onBrokenMarkdownLinks: 'throw',
    },
  },

  i18n: {
    defaultLocale: 'en',
    locales: ['en'],
  },

  plugins: [llmsTxtPlugin],

  presets: [
    [
      'classic',
      {
        docs: {
          routeBasePath: '/',
          sidebarPath: './sidebars.ts',
          editUrl: `${repository}/edit/main/docs/`,
        },
        blog: false,
        theme: {
          customCss: './src/css/custom.css',
        },
      } satisfies Preset.Options,
    ],
  ],

  themeConfig: {
    image: 'img/social-card.png',
    colorMode: {
      respectPrefersColorScheme: true,
    },
    navbar: {
      title: 'Hisar',
      logo: {
        alt: 'Hisar',
        src: 'img/logo.svg',
      },
      items: [
        {
          type: 'docSidebar',
          sidebarId: 'docs',
          position: 'left',
          label: 'Docs',
        },
        {
          href: `${repository}/releases`,
          label: 'Changelog',
          position: 'right',
        },
        {
          href: 'https://tryhisar.com',
          label: 'Website',
          position: 'right',
        },
        {
          href: repository,
          label: 'GitHub',
          position: 'right',
        },
      ],
    },
    footer: {
      style: 'dark',
      links: [
        {
          title: 'Hisar',
          items: [
            {label: 'Website', href: 'https://tryhisar.com'},
            {label: 'Download', href: 'https://tryhisar.com/download'},
            {label: 'Changelog', href: `${repository}/releases`},
          ],
        },
        {
          title: 'Source',
          items: [
            {label: 'Hisar on GitHub', href: repository},
            {label: 'These docs on GitHub', href: `${repository}/tree/main/docs`},
            {label: 'llms.txt', href: `${siteURL}/llms.txt`},
          ],
        },
      ],
      copyright: `Copyright © ${new Date().getFullYear()} Hisar.`,
    },
    prism: {
      theme: prismThemes.github,
      darkTheme: prismThemes.dracula,
      additionalLanguages: ['bash', 'json', 'yaml', 'go'],
    },
  } satisfies Preset.ThemeConfig,
};

export default config;
