// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightLinksValidator from 'starlight-links-validator';

const repo = 'https://github.com/Mark7888/open-app-localizer';

// Published to GitHub Pages as a project site (SPEC §23), so every page lives
// under /open-app-localizer/. Links inside pages must include that prefix.
//
// The sidebar lists only what the app does today. Pages for the editor, the
// resolve steps and AI translation are added with those features.
export default defineConfig({
	site: 'https://mark7888.github.io',
	base: '/open-app-localizer',
	integrations: [
		starlight({
			title: 'Open App Localizer',
			description:
				'A desktop app that keeps the i18next translation files of a GitHub repository in sync with a primary language.',
			logo: { src: './src/assets/logo.svg' },
			favicon: '/favicon.svg',
			social: [{ icon: 'github', label: 'GitHub', href: repo }],
			editLink: { baseUrl: `${repo}/edit/master/docs/site/` },
			lastUpdated: true,
			customCss: ['./src/styles/custom.css'],
			plugins: [starlightLinksValidator()],
			sidebar: [
				{
					label: 'Start here',
					items: ['getting-started', 'how-it-works'],
				},
				{
					label: 'Install',
					items: [
						'install/requirements',
						'install/windows',
						'install/macos',
						'install/linux',
						'install/updates',
						'install/uninstall',
					],
				},
				{
					label: 'Using Open App Localizer',
					items: [
						'guides/add-a-repository',
						'guides/set-up-a-project',
						'guides/branches-and-pulling',
						'guides/the-editor',
						'guides/languages',
						'guides/ai',
						'guides/settings',
						'guides/troubleshooting',
					],
				},
				{
					label: 'Reviewing changes',
					items: [
						'review/the-steps',
						'review/language-changes',
						'review/renames',
						'review/deletions',
						'review/translations',
						'review/apply-and-push',
					],
				},
				{
					label: 'Reference',
					items: [
						'reference/config-file',
						'reference/snapshot-files',
						'reference/i18next-features',
						'reference/problems',
						'reference/keyboard-shortcuts',
						'reference/privacy',
						'reference/faq',
					],
				},
				{
					label: 'Contributing',
					items: ['contributing/development', 'contributing/repository'],
				},
			],
		}),
	],
});
