/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Undelivered_TitleInputs */

const en_cli_login_undelivered_title = /** @type {(inputs: Cli_Login_Undelivered_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Approved, but your terminal could not be reached`)
};

const en_xa2_cli_login_undelivered_title = /** @type {(inputs: Cli_Login_Undelivered_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Àþþŕòѵèð, ƀùť ýòùŕ ťèŕɱìñàł çòùłð ñòť ƀè ŕèàçĥèð ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "Approved, but your terminal could not be reached" |
*
* @param {Cli_Login_Undelivered_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_undelivered_title = /** @type {((inputs?: Cli_Login_Undelivered_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Undelivered_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_undelivered_title(inputs)
	return en_cli_login_undelivered_title(inputs)
});