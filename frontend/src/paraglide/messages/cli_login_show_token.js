/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Show_TokenInputs */

const en_cli_login_show_token = /** @type {(inputs: Cli_Login_Show_TokenInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Show the token`)
};

const en_xa2_cli_login_show_token = /** @type {(inputs: Cli_Login_Show_TokenInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šĥòŵ ťĥè ťòķèñ ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Show the token" |
*
* @param {Cli_Login_Show_TokenInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_show_token = /** @type {((inputs?: Cli_Login_Show_TokenInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Show_TokenInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_show_token(inputs)
	return en_cli_login_show_token(inputs)
});