/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_EditInputs */

const en_identities_edit = /** @type {(inputs: Identities_EditInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Edit`)
};

const en_xa2_identities_edit = /** @type {(inputs: Identities_EditInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Èðìť ъеz]`)
};

/**
* | output |
* | --- |
* | "Edit" |
*
* @param {Identities_EditInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_edit = /** @type {((inputs?: Identities_EditInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_EditInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_edit(inputs)
	return en_identities_edit(inputs)
});