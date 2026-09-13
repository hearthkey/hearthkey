/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Setup_EmailInputs */

const en_setup_email = /** @type {(inputs: Setup_EmailInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Email`)
};

const en_xa2_setup_email = /** @type {(inputs: Setup_EmailInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Èɱàìł ъеz]`)
};

/**
* | output |
* | --- |
* | "Email" |
*
* @param {Setup_EmailInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const setup_email = /** @type {((inputs?: Setup_EmailInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Setup_EmailInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_setup_email(inputs)
	return en_setup_email(inputs)
});