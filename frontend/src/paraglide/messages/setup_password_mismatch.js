/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_Password_MismatchInputs */

const en_setup_password_mismatch = /** @type {(inputs: Setup_Password_MismatchInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The passwords do not match.`)
};

const en_xa2_setup_password_mismatch = /** @type {(inputs: Setup_Password_MismatchInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè þàššŵòŕðš ðò ñòť ɱàťçĥ. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "The passwords do not match." |
*
* @param {Setup_Password_MismatchInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_password_mismatch = /** @type {((inputs?: Setup_Password_MismatchInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_Password_MismatchInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_password_mismatch(inputs)
	return en_setup_password_mismatch(inputs)
});