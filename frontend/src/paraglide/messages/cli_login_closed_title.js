/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Closed_TitleInputs */

const en_cli_login_closed_title = /** @type {(inputs: Cli_Login_Closed_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`This login request is no longer open`)
};

const en_xa2_cli_login_closed_title = /** @type {(inputs: Cli_Login_Closed_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥìš łòĝìñ ŕèɋùèšť ìš ñò łòñĝèŕ òþèñ ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "This login request is no longer open" |
*
* @param {Cli_Login_Closed_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_closed_title = /** @type {((inputs?: Cli_Login_Closed_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Closed_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_closed_title(inputs)
	return en_cli_login_closed_title(inputs)
});