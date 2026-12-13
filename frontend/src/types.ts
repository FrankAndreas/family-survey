import type { Schemas } from './apiTypes';

export type User = Schemas['MeOut'];
export type Person = Schemas['PersonOut'];
export type Role = User['role'];
export type Language = User['language'];
