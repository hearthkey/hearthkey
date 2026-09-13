/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Delivered_IntroInputs */

const en_cli_login_delivered_intro = /** @type {(inputs: Cli_Login_Delivered_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The command line is signed in and has carried on.`)
};

const en_xa2_cli_login_delivered_intro = /** @type {(inputs: Cli_Login_Delivered_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè çòɱɱàñð łìñè ìš šìĝñèð ìñ àñð ĥàš çàŕŕìèð òñ. ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "The command line is signed in and has carried on." |
*
* @param {Cli_Login_Delivered_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_delivered_intro = /** @type {((inputs?: Cli_Login_Delivered_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Delivered_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_delivered_intro(inputs)
	return en_cli_login_delivered_intro(inputs)
});