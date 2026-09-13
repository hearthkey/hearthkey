/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Sign_Out_Everywhere_TitleInputs */

const en_account_sign_out_everywhere_title = /** @type {(inputs: Account_Sign_Out_Everywhere_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Sign out everywhere?`)
};

const en_xa2_account_sign_out_everywhere_title = /** @type {(inputs: Account_Sign_Out_Everywhere_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šìĝñ òùť èѵèŕýŵĥèŕè? ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Sign out everywhere?" |
*
* @param {Account_Sign_Out_Everywhere_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_sign_out_everywhere_title = /** @type {((inputs?: Account_Sign_Out_Everywhere_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Sign_Out_Everywhere_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_sign_out_everywhere_title(inputs)
	return en_account_sign_out_everywhere_title(inputs)
});