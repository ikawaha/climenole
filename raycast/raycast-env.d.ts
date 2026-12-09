/// <reference types="@raycast/api">

/* 🚧 🚧 🚧
 * This file is auto-generated from the extension's manifest.
 * Do not modify manually. Instead, update the `package.json` file.
 * 🚧 🚧 🚧 */

/* eslint-disable @typescript-eslint/ban-types */

type ExtensionPreferences = {
  /** Address - Where climenole listens (CLIMENOLE_ADDR). */
  "address": string
}

/** Preferences accessible in all the extension's commands */
declare type Preferences = ExtensionPreferences

declare namespace Preferences {
  /** Preferences accessible in the `todos` command */
  export type Todos = ExtensionPreferences & {}
  /** Preferences accessible in the `sessions` command */
  export type Sessions = ExtensionPreferences & {}
}

declare namespace Arguments {
  /** Arguments passed to the `todos` command */
  export type Todos = {}
  /** Arguments passed to the `sessions` command */
  export type Sessions = {}
}

