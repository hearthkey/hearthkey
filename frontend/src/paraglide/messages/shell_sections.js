/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Shell_SectionsInputs */

const en_shell_sections = /** @type {(inputs: Shell_SectionsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Sections`)
};

const en_xa2_shell_sections = /** @type {(inputs: Shell_SectionsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šèçťìòñš ъеz]`)
};

/**
* | output |
* | --- |
* | "Sections" |
*
* @param {Shell_SectionsInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_sections = /** @type {((inputs?: Shell_SectionsInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Shell_SectionsInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_shell_sections(inputs)
	return en_shell_sections(inputs)
});