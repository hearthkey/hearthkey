/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_TerminalInputs */

const en_cli_login_terminal = /** @type {(inputs: Cli_Login_TerminalInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Terminal`)
};

const en_xa2_cli_login_terminal = /** @type {(inputs: Cli_Login_TerminalInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťèŕɱìñàł ъеz]`)
};

/**
* | output |
* | --- |
* | "Terminal" |
*
* @param {Cli_Login_TerminalInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_terminal = /** @type {((inputs?: Cli_Login_TerminalInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_TerminalInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_terminal(inputs)
	return en_cli_login_terminal(inputs)
});