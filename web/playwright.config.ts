import { defineConfig, devices } from '@playwright/test';
import { BINARY, TEST_PORT, TEST_SESSION, serverArgs } from './e2e/data.ts';

const signedIn = { storageState: TEST_SESSION };

export default defineConfig({
	testDir: 'e2e',
	outputDir: 'e2e/results',
	fullyParallel: true,
	// NIXDECK_TEST_E2E_WORKERS in .env caps the tests at once; unset, Playwright's own choice.
	workers: Number(process.env.NIXDECK_TEST_E2E_WORKERS) || undefined,
	// The CI's machines draw without a graphics card: a test that resizes the window many times is slow.
	timeout: process.env.CI ? 180_000 : 30_000,
	forbidOnly: true,
	reporter: 'list',
	use: { baseURL: `http://127.0.0.1:${TEST_PORT}` },
	projects: [
		{ name: 'sign-in', testMatch: /sign-in\.setup\.ts/ },
		{
			name: 'chromium',
			use: { ...devices['Desktop Chrome'], ...signedIn },
			dependencies: ['sign-in']
		},
		{
			name: 'webkit',
			use: { ...devices['Desktop Safari'], ...signedIn },
			dependencies: ['sign-in']
		},
		// A phone, for what only touch and a narrow window show.
		{
			name: 'phone',
			// At one pixel a point: at a phone's three, drawing without a graphics card takes minutes.
			use: { ...devices['iPhone 15'], deviceScaleFactor: 1, ...signedIn },
			dependencies: ['sign-in'],
			testMatch: /(layout|touch)\.spec\.ts/
		}
	],
	// The binary `just test-e2e` builds, on data made fresh every run. With the test server
	// already up, the run stops instead of making the data again under it.
	webServer: {
		command: `node e2e/data.ts && exec ${BINARY} ${serverArgs().join(' ')}`,
		url: `http://127.0.0.1:${TEST_PORT}/api/health`,
		reuseExistingServer: false
	}
});
