/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Status_VersionInputs */

const en_status_version = /** @type {(inputs: Status_VersionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Version`)
};

const en_xa2_status_version = /** @type {(inputs: Status_VersionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ѵèŕšìòñ ъеz]`)
};

/**
* | output |
* | --- |
* | "Version" |
*
* @param {Status_VersionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_version = /** @type {((inputs?: Status_VersionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Status_VersionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_status_version(inputs)
	return en_status_version(inputs)
});