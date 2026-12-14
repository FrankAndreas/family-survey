import '@testing-library/jest-dom/vitest';
import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';
import { forgetConfig } from './config';

// Without vitest's globals, Testing Library doesn't unmount between tests by itself
afterEach(cleanup);
// Each test asks for the app's settings afresh (they are kept per page load)
afterEach(forgetConfig);
