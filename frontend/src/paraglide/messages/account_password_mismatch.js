/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Password_MismatchInputs */

const en_account_password_mismatch = /** @type {(inputs: Account_Password_MismatchInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The passwords do not match.`)
};

const en_xa2_account_password_mismatch = /** @type {(inputs: Account_Password_MismatchInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè þàššŵòŕðš ðò ñòť ɱàťçĥ. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "The passwords do not match." |
*
* @param {Account_Password_MismatchInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_password_mismatch = /** @type {((inputs?: Account_Password_MismatchInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Password_MismatchInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_password_mismatch(inputs)
	return en_account_password_mismatch(inputs)
});