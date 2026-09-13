/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_UnnamedInputs */

const en_cli_login_unnamed = /** @type {(inputs: Cli_Login_UnnamedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`unnamed`)
};

const en_xa2_cli_login_unnamed = /** @type {(inputs: Cli_Login_UnnamedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ùññàɱèð ъеz]`)
};

/**
* | output |
* | --- |
* | "unnamed" |
*
* @param {Cli_Login_UnnamedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_unnamed = /** @type {((inputs?: Cli_Login_UnnamedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_UnnamedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_unnamed(inputs)
	return en_cli_login_unnamed(inputs)
});