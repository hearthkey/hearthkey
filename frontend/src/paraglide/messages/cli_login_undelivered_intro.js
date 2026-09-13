/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Undelivered_IntroInputs */

const en_cli_login_undelivered_intro = /** @type {(inputs: Cli_Login_Undelivered_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That is expected when the command line runs on another machine. It will collect this sign-in from the server by itself within a few seconds. If it does not, paste the token below into the terminal.`)
};

const en_xa2_cli_login_undelivered_intro = /** @type {(inputs: Cli_Login_Undelivered_IntroInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť ìš èҳþèçťèð ŵĥèñ ťĥè çòɱɱàñð łìñè ŕùñš òñ àñòťĥèŕ ɱàçĥìñè. Ìť ŵìłł çòłłèçť ťĥìš šìĝñ-ìñ ƒŕòɱ ťĥè šèŕѵèŕ ƀý ìťšèłƒ ŵìťĥìñ à ƒèŵ šèçòñðš. Ìƒ ìť ðòèš ñòť, þàšťè ťĥè ťòķèñ ƀèłòŵ ìñťò ťĥè ťèŕɱìñàł. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "That is expected when the command line runs on another machine. It will collect this sign-in from the server by itself within a few seconds. If it does not, ..." |
*
* @param {Cli_Login_Undelivered_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_undelivered_intro = /** @type {((inputs?: Cli_Login_Undelivered_IntroInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Undelivered_IntroInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_undelivered_intro(inputs)
	return en_cli_login_undelivered_intro(inputs)
});