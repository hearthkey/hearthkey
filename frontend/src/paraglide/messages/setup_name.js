/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_NameInputs */

const en_setup_name = /** @type {(inputs: Setup_NameInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Name`)
};

const en_xa2_setup_name = /** @type {(inputs: Setup_NameInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñàɱè ъеz]`)
};

/**
* | output |
* | --- |
* | "Name" |
*
* @param {Setup_NameInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_name = /** @type {((inputs?: Setup_NameInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_NameInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_name(inputs)
	return en_setup_name(inputs)
});