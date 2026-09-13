/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_SubmitInputs */

const en_setup_submit = /** @type {(inputs: Setup_SubmitInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Create account and sign in`)
};

const en_xa2_setup_submit = /** @type {(inputs: Setup_SubmitInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çŕèàťè àççòùñť àñð šìĝñ ìñ ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Create account and sign in" |
*
* @param {Setup_SubmitInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_submit = /** @type {((inputs?: Setup_SubmitInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_SubmitInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_submit(inputs)
	return en_setup_submit(inputs)
});