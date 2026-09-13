/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_StartedInputs */

const en_cli_login_started = /** @type {(inputs: Cli_Login_StartedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Started`)
};

const en_xa2_cli_login_started = /** @type {(inputs: Cli_Login_StartedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šťàŕťèð ъеz]`)
};

/**
* | output |
* | --- |
* | "Started" |
*
* @param {Cli_Login_StartedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_started = /** @type {((inputs?: Cli_Login_StartedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_StartedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_started(inputs)
	return en_cli_login_started(inputs)
});