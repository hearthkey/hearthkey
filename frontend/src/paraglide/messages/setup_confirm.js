/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_ConfirmInputs */

const en_setup_confirm = /** @type {(inputs: Setup_ConfirmInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Confirm password`)
};

const en_xa2_setup_confirm = /** @type {(inputs: Setup_ConfirmInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòñƒìŕɱ þàššŵòŕð ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Confirm password" |
*
* @param {Setup_ConfirmInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_confirm = /** @type {((inputs?: Setup_ConfirmInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_ConfirmInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_confirm(inputs)
	return en_setup_confirm(inputs)
});