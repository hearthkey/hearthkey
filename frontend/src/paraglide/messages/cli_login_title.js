/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_TitleInputs */

const en_cli_login_title = /** @type {(inputs: Cli_Login_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Authorize this terminal?`)
};

const en_xa2_cli_login_title = /** @type {(inputs: Cli_Login_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Àùťĥòŕìžè ťĥìš ťèŕɱìñàł? ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Authorize this terminal?" |
*
* @param {Cli_Login_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_title = /** @type {((inputs?: Cli_Login_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_title(inputs)
	return en_cli_login_title(inputs)
});