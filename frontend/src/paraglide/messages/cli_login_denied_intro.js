/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Denied_IntroInputs */

const en_cli_login_denied_intro = /** @type {(inputs: Cli_Login_Denied_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The terminal was told no. Nothing was signed in.`)
};

const en_xa2_cli_login_denied_intro = /** @type {(inputs: Cli_Login_Denied_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè ťèŕɱìñàł ŵàš ťòłð ñò. Ñòťĥìñĝ ŵàš šìĝñèð ìñ. ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "The terminal was told no. Nothing was signed in." |
*
* @param {Cli_Login_Denied_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_denied_intro = /** @type {((inputs?: Cli_Login_Denied_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Denied_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_denied_intro(inputs)
	return en_cli_login_denied_intro(inputs)
});