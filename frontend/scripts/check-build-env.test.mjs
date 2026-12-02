import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkBuildEnv } from './check-build-env.mjs';

test('dev は問題あり', () => {
  assert.ok(checkBuildEnv({ VITE_AUTH_MODE: 'dev' }).length > 0);
});

test('未設定は問題あり（3 つとも指摘）', () => {
  assert.equal(checkBuildEnv({}).length, 3);
});

test('cognito で 3 つそろえば問題なし', () => {
  assert.deepEqual(
    checkBuildEnv({ VITE_AUTH_MODE: 'cognito', VITE_COGNITO_DOMAIN: 'https://d.example', VITE_COGNITO_CLIENT_ID: 'abc' }),
    [],
  );
});

test('cognito でもドメインやクライアント ID が空なら問題あり', () => {
  assert.equal(checkBuildEnv({ VITE_AUTH_MODE: 'cognito', VITE_COGNITO_DOMAIN: '', VITE_COGNITO_CLIENT_ID: 'abc' }).length, 1);
  assert.equal(checkBuildEnv({ VITE_AUTH_MODE: 'cognito', VITE_COGNITO_DOMAIN: 'x', VITE_COGNITO_CLIENT_ID: ' ' }).length, 1);
});
