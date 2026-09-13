/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Cli_Login_Delivered_TitleInputs */

const en_cli_login_delivered_title = /** @type {(inputs: Cli_Login_Delivered_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Return to your terminal`)
};

const en_xa2_cli_login_delivered_title = /** @type {(inputs: Cli_Login_Delivered_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ŕèťùŕñ ťò ýòùŕ ťèŕɱìñàł ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Return to your terminal" |
*
* @param {Cli_Login_Delivered_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_delivered_title = /** @type {((inputs?: Cli_Login_Delivered_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Cli_Login_Delivered_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_cli_login_delivered_title(inputs)
	return en_cli_login_delivered_title(inputs)
});