/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Password_DescriptionInputs */

const en_account_password_description = /** @type {(inputs: Account_Password_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Changing it signs out your other sessions; this one stays.`)
};

const en_xa2_account_password_description = /** @type {(inputs: Account_Password_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çĥàñĝìñĝ ìť šìĝñš òùť ýòùŕ òťĥèŕ šèššìòñš; ťĥìš òñè šťàýš. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Changing it signs out your other sessions; this one stays." |
*
* @param {Account_Password_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_description = /** @type {((inputs?: Account_Password_DescriptionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Password_DescriptionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_password_description(inputs)
	return en_account_password_description(inputs)
});