/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_IntroInputs */

const en_cli_login_intro = /** @type {(inputs: Cli_Login_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A command line asked to sign in as you. Approve it only if you just ran the login command yourself.`)
};

const en_xa2_cli_login_intro = /** @type {(inputs: Cli_Login_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À çòɱɱàñð łìñè àšķèð ťò šìĝñ ìñ àš ýòù. Àþþŕòѵè ìť òñłý ìƒ ýòù ĵùšť ŕàñ ťĥè łòĝìñ çòɱɱàñð ýòùŕšèłƒ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "A command line asked to sign in as you. Approve it only if you just ran the login command yourself." |
*
* @param {Cli_Login_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_intro = /** @type {((inputs?: Cli_Login_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_intro(inputs)
	return en_cli_login_intro(inputs)
});