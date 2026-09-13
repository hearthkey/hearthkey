/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_DenyInputs */

const en_cli_login_deny = /** @type {(inputs: Cli_Login_DenyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Deny`)
};

const en_xa2_cli_login_deny = /** @type {(inputs: Cli_Login_DenyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ðèñý ъеz]`)
};

/**
* | output |
* | --- |
* | "Deny" |
*
* @param {Cli_Login_DenyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_deny = /** @type {((inputs?: Cli_Login_DenyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_DenyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_deny(inputs)
	return en_cli_login_deny(inputs)
});