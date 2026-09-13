/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Sign_Out_Everywhere_ConfirmInputs */

const en_account_sign_out_everywhere_confirm = /** @type {(inputs: Account_Sign_Out_Everywhere_ConfirmInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Sign out everywhere`)
};

const en_xa2_account_sign_out_everywhere_confirm = /** @type {(inputs: Account_Sign_Out_Everywhere_ConfirmInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šìĝñ òùť èѵèŕýŵĥèŕè ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Sign out everywhere" |
*
* @param {Account_Sign_Out_Everywhere_ConfirmInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_sign_out_everywhere_confirm = /** @type {((inputs?: Account_Sign_Out_Everywhere_ConfirmInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Sign_Out_Everywhere_ConfirmInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_sign_out_everywhere_confirm(inputs)
	return en_account_sign_out_everywhere_confirm(inputs)
});