/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ version: NonNullable<unknown> }} Shell_Server_VersionInputs */

const en_shell_server_version = /** @type {(inputs: Shell_Server_VersionInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`server ${i?.version}`)
};

const en_xa2_shell_server_version = /** @type {(inputs: Shell_Server_VersionInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[šèŕѵèŕ ${i?.version} ъеz]`)
};

/**
* | output |
* | --- |
* | "server {version}" |
*
* @param {Shell_Server_VersionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_server_version = /** @type {((inputs: Shell_Server_VersionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_Server_VersionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_server_version(inputs)
	return en_shell_server_version(inputs)
});